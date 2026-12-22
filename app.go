package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"kubescope/internal/explain"
	"kubescope/internal/graph"
	"kubescope/internal/i18n"
	"kubescope/internal/kube"
)

// EventGraphChanged is emitted (debounced) when anything in the cluster
// changes; the frontend then re-fetches the graph of its namespace.
const EventGraphChanged = "graph:changed"

// EventActivity is emitted for every entry added to the activity log.
const EventActivity = "activity"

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

	// activity records the kubectl equivalents of what Kubescope does.
	activity *kube.ActivityLog
	// planKubectl maps a plan id to the kubectl command it was reviewed as.
	planMu      sync.Mutex
	planKubectl map[string]string
}

func NewApp() *App {
	a := &App{planKubectl: map[string]string{}}
	a.activity = kube.NewActivityLog(func(e kube.ActivityEntry) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, EventActivity, e)
		}
	})
	return a
}

// record adds one action to the activity log, timed from start.
func (a *App) record(start time.Time, command string, ok bool, summary, output string) {
	a.activity.Add(kube.ActivityEntry{
		Time:       start,
		Command:    command,
		OK:         ok,
		Summary:    summary,
		Output:     output,
		DurationMs: time.Since(start).Milliseconds(),
	})
}

// Activity returns the kubectl equivalents of the recent actions, oldest first.
func (a *App) Activity() []kube.ActivityEntry { return a.activity.Entries() }

// ClearActivity empties the activity log.
func (a *App) ClearActivity() { a.activity.Clear() }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) shutdown(context.Context) {
	a.StopLogs()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cluster != nil {
		a.cluster.Close()
	}
}

// SetLanguage selects the language of the texts the backend produces.
func (a *App) SetLanguage(lang string) { i18n.SetLanguage(lang) }

// translatedError is a sentinel error whose message follows the language.
type translatedError string

func (e translatedError) Error() string { return i18n.Text(string(e)) }

const errNotConnected = translatedError("not connected to a cluster")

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
	// CanListNamespaces is false when the user has to type a namespace.
	CanListNamespaces bool `json:"canListNamespaces"`
}

// Connect switches to a kubeconfig context and starts watching it.
func (a *App) Connect(contextName string) (ConnectResult, error) {
	start := time.Now()
	command := "kubectl config use-context " + contextName
	c, err := kube.Connect(a.ctx, contextName, func() {
		runtime.EventsEmit(a.ctx, EventGraphChanged)
	})
	if err != nil {
		a.record(start, command, false, err.Error(), "")
		return ConnectResult{}, err
	}
	summary := i18n.T("Connected to context %s", contextName)
	if !c.ClusterWide() {
		summary = i18n.T("Connected to context %s (no cluster-wide read rights: loading per namespace)", contextName)
	}
	a.record(start, command, true, summary, "")
	a.StopLogs()
	a.mu.Lock()
	if a.cluster != nil {
		a.cluster.Close()
	}
	a.cluster = c
	a.writesEnabled = false // every new connection starts read-only
	a.mu.Unlock()
	a.planMu.Lock()
	a.planKubectl = map[string]string{}
	a.planMu.Unlock()

	ns, err := c.Namespaces()
	return ConnectResult{Context: contextName, Namespaces: ns, Production: kube.LooksLikeProduction(contextName),
		CanListNamespaces: c.CanListNamespaces()}, err
}

// Namespaces lists namespaces of the connected cluster.
func (a *App) Namespaces() ([]string, error) {
	c, err := a.current()
	if err != nil {
		return nil, err
	}
	start := time.Now()
	const command = "kubectl get namespaces"
	ns, err := c.Namespaces()
	if err != nil {
		a.record(start, command, false, err.Error(), "")
		return ns, err
	}
	a.record(start, command, true, i18n.T("%d namespaces", len(ns)), strings.Join(ns, "\n"))
	return ns, nil
}

// Graph returns the relationship graph of a namespace.
func (a *App) Graph(namespace string) (graph.Graph, error) {
	c, err := a.current()
	if err != nil {
		return graph.Graph{}, err
	}
	start := time.Now()
	command := fmt.Sprintf("kubectl get deploy,rs,sts,ds,pod,svc,ing,cm,secret,pvc,sa -n %s", namespace)
	g, err := c.Graph(namespace)
	if err != nil {
		a.record(start, command, false, err.Error(), "")
		return g, err
	}
	a.record(start, command, true, i18n.T("%d objects, %d with problems", len(g.Nodes), problemNodes(g)), "")
	return g, nil
}

func problemNodes(g graph.Graph) int {
	n := 0
	for _, node := range g.Nodes {
		if len(node.Warnings) > 0 {
			n++
		}
	}
	return n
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
	yamlCommand := fmt.Sprintf("kubectl get %s/%s -n %s -o yaml", strings.ToLower(kind), name, namespace)
	start := time.Now()
	if y, err := c.YAML(kind, namespace, name); err == nil {
		d.YAML = y
		a.record(start, yamlCommand, true, i18n.T("YAML of %s %s", kind, name), y)
	} else {
		a.record(start, yamlCommand, false, err.Error(), "")
	}
	eventsCommand := fmt.Sprintf("kubectl get events -n %s --field-selector involvedObject.kind=%s,involvedObject.name=%s -o json", namespace, kind, name)
	start = time.Now()
	if ev, err := c.Events(a.ctx, namespace, kind, name); err == nil {
		d.Events = ev
		out, _ := json.MarshalIndent(ev, "", "  ")
		a.record(start, eventsCommand, true, i18n.T("%d events", len(ev)), string(out))
	} else {
		a.record(start, eventsCommand, false, err.Error(), "")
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
	command := logsCommand(o)
	a.record(time.Now(), command, true, i18n.T("Log stream started"), "")
	go func() {
		streamStart := time.Now()
		err := c.StreamLogs(ctx, o, func(lines []string) {
			runtime.EventsEmit(a.ctx, EventLogLines, LogLines{Stream: id, Lines: lines})
		})
		end := LogEnd{Stream: id}
		if err != nil && ctx.Err() == nil {
			end.Error = err.Error()
		}
		runtime.EventsEmit(a.ctx, EventLogEnd, end)
		switch {
		case end.Error != "":
			a.record(streamStart, command, false, end.Error, "")
		case ctx.Err() != nil:
			a.record(streamStart, command, true, i18n.T("Log stream stopped"), "")
		default:
			a.record(streamStart, command, true, i18n.T("Log stream ended"), "")
		}
	}()
	return id, nil
}

// logsCommand is the kubectl command that shows the same log stream.
func logsCommand(o kube.LogOptions) string {
	parts := []string{"kubectl", "logs", o.Pod, "-n", o.Namespace}
	if o.Container != "" {
		parts = append(parts, "-c", o.Container)
	}
	if o.Previous {
		parts = append(parts, "--previous")
	} else {
		parts = append(parts, "-f")
	}
	return strings.Join(append(parts, fmt.Sprintf("--tail=%d", o.TailLines)), " ")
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

const errReadOnly = translatedError("Kubescope is read-only: enable writes first")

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
	start := time.Now()
	p, err := c.PlanAction(a.ctx, action)
	if err != nil {
		a.record(start, fmt.Sprintf("kubectl %s/%s -n %s --dry-run=server", strings.ToLower(action.Kind), action.Name, action.Namespace), false, err.Error(), "")
		return p, err
	}
	a.record(start, p.Kubectl+" --dry-run=server", true, p.Summary, p.Diff)
	a.planMu.Lock()
	a.planKubectl[p.PlanID] = p.Kubectl
	a.planMu.Unlock()
	return p, nil
}

// ApplyPlan applies a reviewed plan, exactly as it was dry-run.
func (a *App) ApplyPlan(planID string) error {
	c, err := a.writableCluster()
	if err != nil {
		return err
	}
	a.planMu.Lock()
	command, known := a.planKubectl[planID]
	delete(a.planKubectl, planID)
	a.planMu.Unlock()
	if !known {
		command = "kubectl (plan " + planID + ")"
	}
	start := time.Now()
	if err := c.ApplyPlan(a.ctx, planID); err != nil {
		a.record(start, command, false, err.Error(), "")
		return err
	}
	a.record(start, command, true, i18n.T("Applied"), "")
	return nil
}
