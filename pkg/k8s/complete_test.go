package k8s

import (
	"reflect"
	"testing"
	"time"
)

// TestListContextsFromKubeconfig covers the one completion that needs no
// cluster: --context is answered entirely out of the kubeconfig, so it keeps
// working on a laptop whose VPN is down.
func TestListContextsFromKubeconfig(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		want   []string
	}{
		{name: "every context, sorted", prefix: "", want: []string{"no-ns", "with-ns"}},
		{name: "filtered by what was typed", prefix: "with", want: []string{"with-ns"}},
		{name: "nothing matches", prefix: "zz", want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kubeconfigWithNamespaces(t, "with-ns")
			if got := ListContexts(tt.prefix); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ListContexts(%q) = %v, want %v", tt.prefix, got, tt.want)
			}
		})
	}
}

// TestCompletionIsSilentWhenTheClusterIsUnreachable is the property the whole
// file is built around: a completion has nowhere to report an error to, and a
// shell that prints a connection failure into the middle of the user's command
// line is worse than one that offers nothing. The kubeconfig fixture points at
// example.invalid, so the API calls below cannot succeed.
func TestCompletionIsSilentWhenTheClusterIsUnreachable(t *testing.T) {
	kubeconfigWithNamespaces(t, "with-ns")

	start := time.Now()
	if got := ListNamespaces("", ""); got != nil {
		t.Errorf("ListNamespaces() = %v, want nil", got)
	}
	if got := ListWorkloadNames("", "default", KindDeployment, ""); got != nil {
		t.Errorf("ListWorkloadNames(deployment) = %v, want nil", got)
	}
	if got := ListWorkloadNames("", "default", KindStatefulSet, ""); got != nil {
		t.Errorf("ListWorkloadNames(statefulset) = %v, want nil", got)
	}

	// Three calls, each bounded by completionTimeout. The assertion is that
	// they are bounded at all: without the timeout on the rest config an
	// unroutable address hangs for the default dial timeout, with the user
	// holding down Tab the whole time.
	if elapsed := time.Since(start); elapsed > 4*completionTimeout {
		t.Errorf("completion took %v with an unreachable cluster, want under %v", elapsed, 4*completionTimeout)
	}
}

func TestMatching(t *testing.T) {
	tests := []struct {
		name   string
		names  []string
		prefix string
		want   []string
	}{
		{
			name:   "sorted, since the API returns whatever order it likes",
			names:  []string{"web", "api", "db"},
			prefix: "",
			want:   []string{"api", "db", "web"},
		},
		{
			// bash filters the list itself; zsh, fish and PowerShell display
			// it as handed over. Filtering here is what makes them agree.
			name:   "prefix match, not substring",
			names:  []string{"owl-app", "my-owl", "owl"},
			prefix: "owl",
			want:   []string{"owl", "owl-app"},
		},
		{
			name:   "no names at all",
			names:  nil,
			prefix: "x",
			want:   []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matching(tt.names, tt.prefix); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("matching(%v, %q) = %v, want %v", tt.names, tt.prefix, got, tt.want)
			}
		})
	}
}
