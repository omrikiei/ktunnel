package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/omrikiei/ktunnel/pkg/k8s"
	"github.com/spf13/cobra"
)

// TestRegisterCompletionsWiresEveryKubeCommand guards the one failure this
// wiring has: RegisterFlagCompletionFunc reports an unknown flag by returning
// an error, and registerKubeFlagCompletion discards it, because a completion
// path must not log. A command that loses its --namespace flag, or a new
// command that never gets one, would therefore go uncompleted in silence.
func TestRegisterCompletionsWiresEveryKubeCommand(t *testing.T) {
	registerCompletions()

	for _, cmd := range []*cobra.Command{exposeCmd, injectCmd, injectDeploymentCmd, injectStatefulSetCmd} {
		for _, flag := range []string{"namespace", "context"} {
			if cmd.Flags().Lookup(flag) == nil {
				t.Errorf("%s has no --%s flag, so its completion was registered against nothing", cmd.CommandPath(), flag)
			}
		}
	}
	if injectDeploymentCmd.ValidArgsFunction == nil {
		t.Error("inject deployment completes no object names")
	}
	if injectStatefulSetCmd.ValidArgsFunction == nil {
		t.Error("inject statefulset completes no object names")
	}
}

// TestCompleteWorkloadNamesStopsAtTheObjectName: everything after the object
// name is a port number, which nothing can enumerate. The directive matters as
// much as the empty list -- without NoFileComp the shell falls back to
// offering the files in the working directory as if they were ports.
func TestCompleteWorkloadNamesStopsAtTheObjectName(t *testing.T) {
	complete := completeWorkloadNames(k8s.KindDeployment)

	names, directive := complete(injectDeploymentCmd, []string{"mydeployment"}, "")
	if names != nil {
		t.Errorf("completing a port suggested %v, want nothing", names)
	}
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v, want ShellCompDirectiveNoFileComp", directive)
	}
}

// TestCompleteKubeconfigBackedFlags covers the completions that answer from
// the kubeconfig alone, through the command-level functions, so the plumbing
// between cobra and pkg/k8s is exercised and not just the lister.
func TestCompleteKubeconfigBackedFlags(t *testing.T) {
	kubeconfigWithContexts(t)

	names, directive := completeContexts(exposeCmd, nil, "with")
	if len(names) != 1 || names[0] != "with-ns" {
		t.Errorf("completeContexts() = %v, want [with-ns]", names)
	}
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Errorf("directive = %v, want ShellCompDirectiveNoFileComp", directive)
	}
}

// kubeconfigWithContexts writes a kubeconfig holding two contexts and points
// KUBECONFIG at it, so the test reads that file and never the developer's own.
func kubeconfigWithContexts(t *testing.T) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	body := `apiVersion: v1
kind: Config
current-context: with-ns
clusters:
- name: c
  cluster:
    server: https://example.invalid:6443
users:
- name: u
  user:
    token: t
contexts:
- name: with-ns
  context:
    cluster: c
    user: u
    namespace: team-a
- name: no-ns
  context:
    cluster: c
    user: u
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("failed writing kubeconfig: %v", err)
	}
	t.Setenv("KUBECONFIG", path)
}
