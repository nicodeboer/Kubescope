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
// Everything here is read-only for now. Write actions will go through a
// server-side dry-run + diff first.
type App struct {
	ctx     context.Context
	mu      sync.Mutex
	cluster *kube.Cluster
}

func NewApp() *App { return &App{} }

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) shutdown(context.Context) {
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
}

// Connect switches to a kubeconfig context and starts watching it.
func (a *App) Connect(contextName string) (ConnectResult, error) {
	c, err := kube.Connect(a.ctx, contextName, func() {
		runtime.EventsEmit(a.ctx, EventGraphChanged)
	})
	if err != nil {
		return ConnectResult{}, err
	}
	a.mu.Lock()
	if a.cluster != nil {
		a.cluster.Close()
	}
	a.cluster = c
	a.mu.Unlock()

	ns, err := c.Namespaces()
	return ConnectResult{Context: contextName, Namespaces: ns}, err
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
}

// Details explains an object: what its kind is, its YAML, recent events
// and the kubectl commands that show the same.
func (a *App) Details(kind, namespace, name string) (Details, error) {
	d := Details{
		Info:     explain.Kind(kind),
		Commands: explain.Commands(kind, namespace, name),
		Events:   []kube.Event{},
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
	return d, nil
}
