// Package cmd implements the command line interface for ktunnel
package cmd

import (
	"github.com/omrikiei/ktunnel/pkg/k8s"
	"github.com/spf13/cobra"
)

// Shell completion, #76. Cobra generates the `completion` subcommand and the
// per-shell scripts on its own, which covers command and flag names; what it
// cannot know is what lives in the cluster. The functions below fill that in:
// the object name `inject` takes, and the two flags whose values come from a
// kubeconfig or an API server.
//
// Everything here runs inside the hidden `__complete` command while the user
// holds down Tab, so it is bound by two rules. It never writes to stdout or
// stderr -- stdout is the suggestion list itself and stderr lands in the
// middle of the command line -- and it never blocks: the cluster reads behind
// it carry their own timeout, and every failure completes to nothing.

// completeWorkloadNames completes the first argument of `inject deployment`
// and `inject statefulset` with the names of that kind in the namespace the
// run would use.
//
// The namespace is resolved exactly as the command itself resolves it, flag
// then kubeconfig context then "default", so that `--namespace x` typed
// earlier on the line changes what is offered. resolveNamespace is not used:
// it logs the decision, and a log line here would be read as a suggestion.
func completeWorkloadNames(kind k8s.WorkloadKind) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		// Past the object name the remaining arguments are ports, which
		// nothing can enumerate. Returning NoFileComp there stops the shell
		// falling back to offering filenames.
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		namespace, _, _ := k8s.ResolveNamespace(KubeContext, Namespace)
		return k8s.ListWorkloadNames(KubeContext, namespace, kind, toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

// completeNamespaces completes --namespace from the cluster.
func completeNamespaces(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return k8s.ListNamespaces(KubeContext, toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeContexts completes --context from the kubeconfig.
func completeContexts(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return k8s.ListContexts(toComplete), cobra.ShellCompDirectiveNoFileComp
}

// registerKubeFlagCompletion wires the two flags whose values ktunnel can
// enumerate. Registration fails only when the flag is not on the command,
// which is a wiring mistake rather than a runtime condition; it is ignored
// here for the same reason the functions above stay silent.
func registerKubeFlagCompletion(cmd *cobra.Command) {
	_ = cmd.RegisterFlagCompletionFunc("namespace", completeNamespaces)
	_ = cmd.RegisterFlagCompletionFunc("context", completeContexts)
}

// registerCompletions is called once, after every command and flag is
// registered, so that it can name flags that init() elsewhere in the package
// added.
func registerCompletions() {
	for _, cmd := range []*cobra.Command{exposeCmd, injectCmd, injectDeploymentCmd, injectStatefulSetCmd} {
		registerKubeFlagCompletion(cmd)
	}
	injectDeploymentCmd.ValidArgsFunction = completeWorkloadNames(k8s.KindDeployment)
	injectStatefulSetCmd.ValidArgsFunction = completeWorkloadNames(k8s.KindStatefulSet)

	// A fixed set, and one the API server rejects late: a typo in
	// --service-type is only reported once the Service is created.
	_ = exposeCmd.RegisterFlagCompletionFunc("service-type",
		cobra.FixedCompletions([]string{"ClusterIP", "NodePort", "LoadBalancer", "ExternalName"}, cobra.ShellCompDirectiveNoFileComp))
}
