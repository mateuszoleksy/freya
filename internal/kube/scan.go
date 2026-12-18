package kube

import (
	"context"
	"fmt"
	"sort"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// Target is one forwardable service port.
type Target struct {
	Namespace   string
	Service     string
	PortName    string
	ServicePort int32
	TargetPort  intstr.IntOrString
	Selector    map[string]string

	// Pods behind the selector at scan time: Ready of Running are ready to
	// serve. Running is -1 when pods could not be listed.
	Ready, Running int
}

// Key identifies the target uniquely within a cluster.
func (t Target) Key() string {
	return fmt.Sprintf("%s/%s:%d", t.Namespace, t.Service, t.ServicePort)
}

// ScanResult holds the forwardable targets plus notes about what was skipped.
type ScanResult struct {
	Targets []Target
	Skipped []string
}

// Scan lists services in the given namespaces (an empty slice means all
// namespaces) and returns one Target per TCP port of each service that
// routes to pods through a selector. A namespace that cannot be listed is
// reported in Skipped; Scan only fails when no namespace could be listed.
func (c *Client) Scan(ctx context.Context, namespaces []string) (ScanResult, error) {
	if len(namespaces) == 0 {
		namespaces = []string{metav1.NamespaceAll}
	}
	var res ScanResult
	var firstErr error
	listed := 0
	for _, ns := range namespaces {
		list, err := c.Set.CoreV1().Services(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			if ctx.Err() != nil {
				return res, fmt.Errorf("listing services in %q: %w", ns, err)
			}
			if firstErr == nil {
				firstErr = fmt.Errorf("listing services in %q: %w", ns, err)
			}
			res.Skipped = append(res.Skipped, fmt.Sprintf("namespace %s: %v", ns, err))
			continue
		}
		listed++
		pods, podsErr := c.Set.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{})
		for _, svc := range list.Items {
			name := svc.Namespace + "/" + svc.Name
			switch {
			case svc.Spec.Type == corev1.ServiceTypeExternalName:
				res.Skipped = append(res.Skipped, name+": ExternalName service")
				continue
			case len(svc.Spec.Selector) == 0:
				res.Skipped = append(res.Skipped, name+": no pod selector")
				continue
			}
			ready, running := -1, -1
			if podsErr == nil {
				ready, running = countPods(pods.Items, svc.Namespace, svc.Spec.Selector)
			}
			for _, p := range svc.Spec.Ports {
				if p.Protocol != "" && p.Protocol != corev1.ProtocolTCP {
					res.Skipped = append(res.Skipped,
						fmt.Sprintf("%s:%d: %s (port-forward is TCP only)", name, p.Port, p.Protocol))
					continue
				}
				res.Targets = append(res.Targets, Target{
					Namespace:   svc.Namespace,
					Service:     svc.Name,
					PortName:    p.Name,
					ServicePort: p.Port,
					TargetPort:  p.TargetPort,
					Selector:    svc.Spec.Selector,
					Ready:       ready,
					Running:     running,
				})
			}
		}
	}
	if listed == 0 && firstErr != nil {
		return res, firstErr
	}
	sort.SliceStable(res.Targets, func(i, j int) bool {
		a, b := res.Targets[i], res.Targets[j]
		if a.Namespace != b.Namespace {
			return a.Namespace < b.Namespace
		}
		if a.Service != b.Service {
			return a.Service < b.Service
		}
		return a.ServicePort < b.ServicePort
	})
	return res, nil
}

// countPods counts the usable (running) pods in namespace ns matching the
// selector, and how many of those are ready.
func countPods(pods []corev1.Pod, ns string, selector map[string]string) (ready, running int) {
	sel := labels.SelectorFromSet(selector)
	for i := range pods {
		p := &pods[i]
		if p.Namespace != ns || !PodUsable(p) || !sel.Matches(labels.Set(p.Labels)) {
			continue
		}
		running++
		if podReady(p) {
			ready++
		}
	}
	return ready, running
}

// ResolvePod picks a pod behind the target's selector (ready pods first,
// then any running pod) and the container port the service port maps to.
func (c *Client) ResolvePod(ctx context.Context, t Target) (string, int32, error) {
	sel := labels.SelectorFromSet(t.Selector).String()
	list, err := c.Set.CoreV1().Pods(t.Namespace).List(ctx, metav1.ListOptions{LabelSelector: sel})
	if err != nil {
		return "", 0, err
	}
	var pick *corev1.Pod
	for i := range list.Items {
		p := &list.Items[i]
		if !PodUsable(p) {
			continue
		}
		if podReady(p) {
			pick = p
			break
		}
		if pick == nil {
			pick = p
		}
	}
	if pick == nil {
		return "", 0, fmt.Errorf("no running pod matches %s", sel)
	}
	port, err := containerPort(pick, t)
	if err != nil {
		return "", 0, err
	}
	return pick.Name, port, nil
}

// PodUsable reports whether a pod can be port-forwarded to at all.
func PodUsable(p *corev1.Pod) bool {
	return p.DeletionTimestamp == nil && p.Status.Phase == corev1.PodRunning
}

func podReady(p *corev1.Pod) bool {
	for _, c := range p.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}

// containerPort mirrors kubectl: numeric targetPort is used as-is (0 means
// "same as the service port"), a named one is looked up in the pod spec.
func containerPort(p *corev1.Pod, t Target) (int32, error) {
	switch {
	case t.TargetPort.Type == intstr.Int && t.TargetPort.IntVal == 0:
		return t.ServicePort, nil
	case t.TargetPort.Type == intstr.Int:
		return t.TargetPort.IntVal, nil
	}
	for _, c := range p.Spec.Containers {
		for _, cp := range c.Ports {
			if cp.Name == t.TargetPort.StrVal {
				return cp.ContainerPort, nil
			}
		}
	}
	return 0, fmt.Errorf("pod %s has no container port named %q", p.Name, t.TargetPort.StrVal)
}
