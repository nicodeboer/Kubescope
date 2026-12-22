package kube

import (
	"bufio"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"

	"kubescope/internal/i18n"
)

// LogOptions selects which log stream to read.
type LogOptions struct {
	Namespace string `json:"namespace"`
	Pod       string `json:"pod"`
	Container string `json:"container"`
	// Previous reads the logs of the previous (crashed) run. Such a stream
	// is complete, so it is never followed.
	Previous  bool  `json:"previous"`
	TailLines int64 `json:"tailLines"`
}

// Containers lists the init and regular containers of a pod.
func (c *Cluster) Containers(namespace, pod string) ([]string, error) {
	obj, err := c.object("Pod", namespace, pod)
	if err != nil {
		return nil, err
	}
	p, ok := obj.(*corev1.Pod)
	if !ok {
		return nil, i18n.Errorf("unexpected object %T for pod %q", obj, pod)
	}
	var out []string
	for _, ct := range p.Spec.InitContainers {
		out = append(out, ct.Name)
	}
	for _, ct := range p.Spec.Containers {
		out = append(out, ct.Name)
	}
	return out, nil
}

// StreamLogs streams the logs of one container until ctx is cancelled or the
// stream ends. Lines are delivered in batches (at most every flushEvery) so
// a chatty container does not flood the UI with one event per line.
func (c *Cluster) StreamLogs(ctx context.Context, o LogOptions, onLines func([]string)) error {
	return streamLogs(ctx, c.client, o, 100*time.Millisecond, onLines)
}

func streamLogs(ctx context.Context, client kubernetes.Interface, o LogOptions, flushEvery time.Duration, onLines func([]string)) error {
	opts := &corev1.PodLogOptions{
		Container: o.Container,
		Previous:  o.Previous,
		Follow:    !o.Previous,
	}
	if o.TailLines > 0 {
		opts.TailLines = &o.TailLines
	}
	stream, err := client.CoreV1().Pods(o.Namespace).GetLogs(o.Pod, opts).Stream(ctx)
	if err != nil {
		return err
	}
	defer stream.Close()

	var (
		mu      sync.Mutex
		pending []string
	)
	flush := func() {
		mu.Lock()
		batch := pending
		pending = nil
		mu.Unlock()
		if len(batch) > 0 {
			onLines(batch)
		}
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(flushEvery)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				flush()
			case <-done:
				return
			}
		}
	}()

	reader := bufio.NewReader(stream)
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			if line[len(line)-1] == '\n' {
				line = line[:len(line)-1]
			}
			mu.Lock()
			pending = append(pending, line)
			mu.Unlock()
		}
		if err != nil {
			flush()
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return nil
			}
			return err
		}
	}
}
