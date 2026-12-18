// Package forward runs port-forward tunnels and keeps them alive: when the
// pod behind a tunnel dies, the tunnel is re-established to a new pod.
package forward

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/util/httpstream"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"

	"github.com/mateuszoleksy/freya/internal/kube"
	"github.com/mateuszoleksy/freya/internal/ports"
)

// Status is a tunnel's lifecycle state.
type Status int

const (
	Connecting Status = iota
	Active
	Reconnecting
	Stopped
	Failed // gave up: retrying cannot help (e.g. the local port is taken)
)

func (s Status) String() string {
	return [...]string{"connecting", "active", "reconnecting", "stopped", "failed"}[s]
}

// Tunnel is one requested forward: localhost:Local -> Target.
type Tunnel struct {
	ID     int
	Target kube.Target
	Local  int
}

// Event reports a tunnel state change, or a log line when Log is set.
type Event struct {
	ID         int
	Status     Status
	Pod        string
	PodPort    int32
	Reconnects int
	Err        string
	Log        string
	Time       time.Time
}

// Engine owns all running tunnels.
type Engine struct {
	client *kube.Client
	events chan Event
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func NewEngine(c *kube.Client) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{client: c, events: make(chan Event, 1024), ctx: ctx, cancel: cancel}
}

// Events delivers tunnel state changes and log lines.
func (e *Engine) Events() <-chan Event { return e.events }

// Start launches every tunnel in its own goroutine.
func (e *Engine) Start(tunnels []Tunnel) {
	for _, t := range tunnels {
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			e.run(t)
		}()
	}
}

// Stop tears down all tunnels and waits (briefly) for them to exit.
func (e *Engine) Stop() {
	e.cancel()
	done := make(chan struct{})
	go func() { e.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

var (
	errPodGone  = errors.New("pod went away")
	errPortBusy = errors.New("local port in use")
)

const (
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
)

func (e *Engine) run(t Tunnel) {
	reconnects := 0
	backoff := minBackoff
	status := Connecting
	for e.ctx.Err() == nil {
		e.emit(Event{ID: t.ID, Status: status, Reconnects: reconnects})

		var pod string
		var podPort int32
		err := checkLocal(t.Local)
		if err == nil {
			pod, podPort, err = e.client.ResolvePod(e.ctx, t.Target)
		}
		if err == nil {
			err = e.forwardOnce(t, pod, podPort, func() {
				backoff = minBackoff
				e.emit(Event{ID: t.ID, Status: Active, Pod: pod, PodPort: podPort, Reconnects: reconnects})
				e.emit(Event{ID: t.ID, Log: fmt.Sprintf("localhost:%d → %s:%d", t.Local, pod, podPort)})
			})
		}
		if e.ctx.Err() != nil {
			break
		}
		if errors.Is(err, errPortBusy) {
			msg := fmt.Sprintf("localhost:%d is in use by another process", t.Local)
			e.emit(Event{ID: t.ID, Status: Failed, Reconnects: reconnects, Err: msg})
			e.emit(Event{ID: t.ID, Log: t.Target.Service + ": " + msg + ", giving up"})
			return
		}
		if err == nil {
			err = errors.New("tunnel closed")
		}
		reconnects++
		status = Reconnecting
		e.emit(Event{ID: t.ID, Status: Reconnecting, Reconnects: reconnects, Err: err.Error()})
		e.emit(Event{ID: t.ID, Log: fmt.Sprintf("%s: %v (retry in %s)", t.Target.Service, err, backoff)})

		select {
		case <-e.ctx.Done():
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, maxBackoff)
	}
	e.emit(Event{ID: t.ID, Status: Stopped, Reconnects: reconnects})
}

// forwardOnce holds one port-forward session open until the pod goes away,
// the connection drops, or the engine stops.
func (e *Engine) forwardOnce(t Tunnel, pod string, podPort int32, onReady func()) error {
	ctx, cancel := context.WithCancelCause(e.ctx)
	defer cancel(nil)

	dialer, err := e.dialer(t.Target.Namespace, pod)
	if err != nil {
		return err
	}

	// The pod may be deleted without the stream noticing promptly; watch it
	// and drop the session ourselves so we can move to a replacement pod.
	go e.watchPod(ctx, t.Target.Namespace, pod, cancel)

	logw := e.logWriter(t)
	defer logw.Close()

	ready := make(chan struct{})
	pf, err := portforward.NewOnAddressesWithContext(ctx, dialer,
		[]string{"localhost"},
		[]string{fmt.Sprintf("%d:%d", t.Local, podPort)},
		ready, io.Discard, logw)
	if err != nil {
		return err
	}
	go func() {
		select {
		case <-ready:
			onReady()
		case <-ctx.Done():
		}
	}()

	err = pf.ForwardPorts()
	if err != nil && strings.Contains(err.Error(), "unable to listen on any of the requested ports") {
		return fmt.Errorf("%w: %v", errPortBusy, err)
	}
	if cause := context.Cause(ctx); errors.Is(cause, errPodGone) {
		return fmt.Errorf("pod %s went away", pod)
	}
	return err
}

// checkLocal fails with errPortBusy when the local port cannot be bound.
func checkLocal(port int) error {
	if !ports.IsFree(port) {
		return errPortBusy
	}
	return nil
}

// dialer prefers the WebSocket tunnel (the default since Kubernetes 1.31)
// and falls back to SPDY for older API servers, exactly like kubectl.
func (e *Engine) dialer(namespace, pod string) (httpstream.Dialer, error) {
	cfg := e.client.Config
	url := e.client.Set.CoreV1().RESTClient().Post().
		Resource("pods").Namespace(namespace).Name(pod).SubResource("portforward").URL()

	transport, upgrader, err := spdy.RoundTripperFor(cfg)
	if err != nil {
		return nil, err
	}
	spdyDialer := spdy.NewDialer(upgrader, &http.Client{Transport: transport}, http.MethodPost, url)

	wsDialer, err := portforward.NewSPDYOverWebsocketDialer(url, cfg)
	if err != nil {
		return spdyDialer, nil
	}
	return portforward.NewFallbackDialer(wsDialer, spdyDialer, func(err error) bool {
		return httpstream.IsUpgradeFailure(err) || httpstream.IsHTTPSProxyError(err)
	}), nil
}

func (e *Engine) watchPod(ctx context.Context, namespace, pod string, cancel context.CancelCauseFunc) {
	opts := metav1.ListOptions{FieldSelector: fields.OneTermEqualSelector("metadata.name", pod).String()}
	for ctx.Err() == nil {
		w, err := e.client.Set.CoreV1().Pods(namespace).Watch(ctx, opts)
		if err != nil {
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			continue
		}
		for ev := range w.ResultChan() {
			switch ev.Type {
			case watch.Deleted:
				w.Stop()
				cancel(errPodGone)
				return
			case watch.Added, watch.Modified:
				if p, ok := ev.Object.(*corev1.Pod); ok && !kube.PodUsable(p) {
					w.Stop()
					cancel(errPodGone)
					return
				}
			}
		}
		w.Stop() // server closed the watch (timeout); re-establish
	}
}

// logWriter turns port-forward's per-connection error output into events.
func (e *Engine) logWriter(t Tunnel) io.WriteCloser {
	r, w := io.Pipe()
	go func() {
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			if line := strings.TrimSpace(sc.Text()); line != "" {
				e.emit(Event{ID: t.ID, Log: t.Target.Service + ": " + line})
			}
		}
		_, _ = io.Copy(io.Discard, r)
	}()
	return w
}

func (e *Engine) emit(ev Event) {
	ev.Time = time.Now()
	select {
	case e.events <- ev:
	case <-e.ctx.Done():
		// Shutting down: deliver if there is room, never block.
		select {
		case e.events <- ev:
		default:
		}
	}
}
