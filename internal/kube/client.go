// Package kube wraps the bits of client-go freya needs: kubeconfig
// contexts, namespace/service discovery and pod resolution.
package kube

import (
	"context"
	"fmt"
	"sort"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Contexts returns every context name in the kubeconfig and the current one.
func Contexts(kubeconfig string) (names []string, current string, err error) {
	raw, err := loader(kubeconfig, "").RawConfig()
	if err != nil {
		return nil, "", fmt.Errorf("reading kubeconfig: %w", err)
	}
	for name := range raw.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, raw.CurrentContext, nil
}

// Client is a connection to one kubeconfig context.
type Client struct {
	Context   string
	Namespace string // the context's default namespace
	Set       kubernetes.Interface
	Config    *rest.Config
}

// NewClient connects to the given context ("" means the current one).
func NewClient(kubeconfig, contextName string) (*Client, error) {
	cc := loader(kubeconfig, contextName)
	cfg, err := cc.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("loading context %q: %w", contextName, err)
	}
	// Many tunnels each resolve pods and open watches; the default
	// client-side rate limit (5 QPS) would make large selections crawl.
	cfg.QPS = 50
	cfg.Burst = 100

	set, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	ns, _, err := cc.Namespace()
	if err != nil || ns == "" {
		ns = "default"
	}
	if contextName == "" {
		raw, _ := cc.RawConfig()
		contextName = raw.CurrentContext
	}
	return &Client{Context: contextName, Namespace: ns, Set: set, Config: cfg}, nil
}

// Namespaces lists all namespace names, sorted.
func (c *Client) Namespaces(ctx context.Context) ([]string, error) {
	list, err := c.Set.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(list.Items))
	for _, ns := range list.Items {
		names = append(names, ns.Name)
	}
	sort.Strings(names)
	return names, nil
}

func loader(kubeconfig, contextName string) clientcmd.ClientConfig {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfig != "" {
		rules.ExplicitPath = kubeconfig
	}
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		rules, &clientcmd.ConfigOverrides{CurrentContext: contextName})
}
