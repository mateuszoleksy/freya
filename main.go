// freya: scan a Kubernetes cluster for service ports and forward the ones
// you pick, all at once, with automatic reconnects.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"
	"k8s.io/klog/v2"

	"github.com/mateuszoleksy/freya/internal/kube"
	"github.com/mateuszoleksy/freya/internal/ui"
)

var version = "dev"

func main() {
	var opts ui.Options

	cmd := &cobra.Command{
		Use:   "freya",
		Short: "ᚠ port-forward the whole realm — a TUI for Kubernetes port-forwarding",
		Long: "freya scans your cluster for services, lets you pick which ports to\n" +
			"forward (all checked by default), and keeps every tunnel alive,\n" +
			"reconnecting to a new pod when the old one goes away.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			silenceKlog()

			names, current, err := kube.Contexts(opts.Kubeconfig)
			if err != nil {
				return err
			}
			opts.Contexts, opts.CurrentContext = names, current
			if opts.Context != "" && !contains(names, opts.Context) {
				return fmt.Errorf("context %q not found in kubeconfig", opts.Context)
			}
			// Namespace flags only make sense once we know the cluster.
			if (len(opts.Namespaces) > 0 || opts.AllNamespaces) && opts.Context == "" {
				opts.Context = current
			}

			_, err = tea.NewProgram(ui.New(opts)).Run()
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&opts.Kubeconfig, "kubeconfig", "", "path to kubeconfig (default: $KUBECONFIG or ~/.kube/config)")
	f.StringVar(&opts.Context, "context", "", "kubeconfig context to use (skips the context picker)")
	f.StringSliceVarP(&opts.Namespaces, "namespace", "n", nil, "namespace(s) to scan, repeatable or comma-separated (skips the namespace picker)")
	f.BoolVarP(&opts.AllNamespaces, "all-namespaces", "A", false, "scan every namespace (skips the namespace picker)")
	f.BoolVar(&opts.NoAnim, "no-anim", false, "don't animate the banner on the dashboard (e.g. over slow SSH)")

	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "freya:", err)
		os.Exit(1)
	}
}

// client-go reports port-forward errors through klog, which writes to
// stderr and would tear through the TUI. Errors reach the UI another way.
func silenceKlog() {
	fs := flag.NewFlagSet("klog", flag.ContinueOnError)
	klog.InitFlags(fs)
	_ = fs.Set("logtostderr", "false")
	_ = fs.Set("alsologtostderr", "false")
	_ = fs.Set("stderrthreshold", "FATAL")
	klog.SetOutput(io.Discard)
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
