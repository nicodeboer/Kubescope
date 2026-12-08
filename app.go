package main

import (
	"context"
	"errors"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"kubescope/internal/explain"
	"kubescope/internal/graph"
	"kubescope/internal/kube"
)

// EventGraphChanged is emitted (debounced) when anything in the cluster
// changes; the frontend then re-fetches the graph of its namespace.
const EventGraphChanged = "graph:changed"

// App is bound to the frontend: every exported method becomes a typed
// function in frontend/wailsjs/go/main/App.
//
// The app is read-only until the user enables writes for the current
// connection. Every write is planned first (server-side dry-run + diff) and
// then applied exactly as reviewed.
type App struct {
	ctx           context.Context
	mu            sync.Mutex
	cluster       *kube.Cluster
	writesEnabled bool

	// One log stream at a time: starting a new one stops the previous.
	logMu     sync.Mutex
	logCancel context.CancelFunc
	logSeq    int
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) shutdown(context.Context) {
	a.StopLogs()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cluster != nil {
		a.cluster.Close()
	}
}

var errNotConnected = errors.New("not connected to a cluster")

func (a *App) current() (*kube.Cluster, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cluster == nil {
		return nil, errNotConnected
	}
	return a.cluster, nil
}

// Contexts lists the kubeconfig contexts.
func (a *App) Contexts() ([]kube.ContextInfo, error) { return kube.Contexts() }

// ConnectResult tells the UI what it can show after connecting.
type ConnectResult struct {
	Context    string   `json:"context"`
	Namespaces []string `json:"namespaces"`
	// Production is true when the context name looks like production.
	Production bool `json:"production"`
}

// Connect switches to a kubeconfig context and starts watching it.
func (a *App) Connect(contextName string) (ConnectResult, error) {
	c, err := kube.Connect(a.ctx, contextName, func() {
		runtime.EventsEmit(a.ctx, EventGraphChanged)
	})
	if err != nil {
		return ConnectResult{}, err
	}
	a.StopLogs()
	a.mu.Lock()
	if a.cluster != nil {
		a.cluster.Close()
	}
	a.cluster = c
	a.writesEnabled = false // every new connection starts read-only
	a.mu.Unlock()

	ns, err := c.Namespaces()
	return ConnectResult{Context: contextName, Namespaces: ns, Production: kube.LooksLikeProduction(contextName)}, err
}

// Namespaces lists namespaces of the connected cluster.
func (a *App) Namespaces() ([]string, error) {
	c, err := a.current()
	if err != nil {
		return nil, err
	}
	return c.Namespaces()
}

// Graph returns the relationship graph of a namespace.
func (a *App) Graph(namespace string) (graph.Graph, error) {
	c, err := a.current()
	if err != nil {
		return graph.Graph{}, err
	}
	return c.Graph(namespace)
}

// Details is everything the side panel shows for one object.
type Details struct {
	Info     explain.KindInfo  `json:"info"`
	Commands []explain.Command `json:"commands"`
	Events   []kube.Event      `json:"events"`
	YAML     string            `json:"yaml"`
	// Containers is only set for pods: the choices for the log viewer.
	Containers []string `json:"containers"`
	// Actions the UI may offer for this kind ("scale", "restart").
	Actions []string `json:"actions"`
}

// Details explains an object: what its kind is, its YAML, recent events
// and the kubectl commands that show the same.
func (a *App) Details(kind, namespace, name string) (Details, error) {
	d := Details{
		Info:     explain.Kind(kind),
		Commands: explain.Commands(kind, namespace, name),
		Events:   []kube.Event{},
		Actions:  kube.AllowedActions(kind),
	}
	c, err := a.current()
	if err != nil {
		return d, err
	}
	// A missing object (referenced but not there) has no YAML: not an error.
	if y, err := c.YAML(kind, namespace, name); err == nil {
		d.YAML = y
	}
	if ev, err := c.Events(a.ctx, namespace, kind, name); err == nil {
		d.Events = ev
	}
	d.Containers = []string{}
	if kind == "Pod" {
		if cs, err := c.Containers(namespace, name); err == nil {
			d.Containers = cs
		}
	}
	return d, nil
}

// Log stream events. Every payload carries the stream id that StartLogs
// returned, so the UI can ignore late lines from a stream it already left.
const (
	EventLogLines = "logs:lines"
	EventLogEnd   = "logs:end"
)

// LogLines is the payload of EventLogLines.
type LogLines struct {
	Stream int      `json:"stream"`
	Lines  []string `json:"lines"`
}

// LogEnd is the payload of EventLogEnd; Error is empty when the stream simply ended.
type LogEnd struct {
	Stream int    `json:"stream"`
	Error  string `json:"error"`
}

// StartLogs starts streaming the logs of one container and returns the
// stream id. Lines arrive as EventLogLines, the end as EventLogEnd.
func (a *App) StartLogs(o kube.LogOptions) (int, error) {
	c, err := a.current()
	if err != nil {
		return 0, err
	}
	a.StopLogs()
	ctx, cancel := context.WithCancel(a.ctx)
	a.logMu.Lock()
	a.logSeq++
	id := a.logSeq
	a.logCancel = cancel
	a.logMu.Unlock()

	if o.TailLines == 0 {
		o.TailLines = 500
	}
	go func() {
		err := c.StreamLogs(ctx, o, func(lines []string) {
			runtime.EventsEmit(a.ctx, EventLogLines, LogLines{Stream: id, Lines: lines})
		})
		end := LogEnd{Stream: id}
		if err != nil && ctx.Err() == nil {
			end.Error = err.Error()
		}
		runtime.EventsEmit(a.ctx, EventLogEnd, end)
	}()
	return id, nil
}

// StopLogs stops the current log stream, if any.
func (a *App) StopLogs() {
	a.logMu.Lock()
	defer a.logMu.Unlock()
	if a.logCancel != nil {
		a.logCancel()
		a.logCancel = nil
	}
}

// SetWritesEnabled switches write actions on or off for the current
// connection. Connecting to a context always switches them off again.
func (a *App) SetWritesEnabled(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cluster == nil {
		return errNotConnected
	}
	a.writesEnabled = on
	return nil
}

var errReadOnly = errors.New("Kubescope is read-only: enable writes first")

func (a *App) writableCluster() (*kube.Cluster, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cluster == nil {
		return nil, errNotConnected
	}
	if !a.writesEnabled {
		return nil, errReadOnly
	}
	return a.cluster, nil
}

// PlanAction dry-runs a change on the API server and returns the diff, the
// kubectl equivalent and warnings. Nothing is changed yet.
func (a *App) PlanAction(action kube.Action) (kube.Plan, error) {
	c, err := a.writableCluster()
	if err != nil {
		return kube.Plan{}, err
	}
	return c.PlanAction(a.ctx, action)
}

// ApplyPlan applies a reviewed plan, exactly as it was dry-run.
func (a *App) ApplyPlan(planID string) error {
	c, err := a.writableCluster()
	if err != nil {
		return err
	}
	return c.ApplyPlan(a.ctx, planID)
}
