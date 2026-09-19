// Package k8s provides Kubernetes integration functionality for ktunnel
package k8s

import (
	"context"
	"sort"
	"strings"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// completionTimeout bounds every cluster call made to complete a word.
//
// Completion runs while the user is holding down Tab: an unreachable cluster,
// a context pointing at a VPN that is down, or an exec credential plugin
// waiting on a browser must all end in "no suggestions" quickly rather than
// hanging the shell. Three seconds is long enough for a local cluster and an
// ordinary round trip, short enough that a dead one is noticed as a pause and
// not as a freeze.
const completionTimeout = 3 * time.Second

// ListContexts returns the context names in the kubeconfig, for completing
// --context. It reads the same kubeconfig ResolveNamespace does, so the two
// cannot disagree about which file is in play.
//
// Every function in this file returns suggestions and nothing else: no error,
// no log line. A completion has no output channel of its own -- anything
// written to stdout becomes a suggestion, and anything written to stderr lands
// in the middle of the user's command line -- so a failure here is silence.
func ListContexts(prefix string) []string {
	raw, err := kubeClientConfig("").RawConfig()
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(raw.Contexts))
	for name := range raw.Contexts {
		names = append(names, name)
	}
	return matching(names, prefix)
}

// ListNamespaces returns the namespaces the current credentials can list, for
// completing --namespace. Listing namespaces is a cluster-scoped read that
// plenty of ktunnel users are not granted -- docs/rbac.yaml does not ask for
// it -- and a forbidden read completes to nothing, which is the same outcome
// as an unreachable cluster and needs no separate handling.
func ListNamespaces(kubeCtx, prefix string) []string {
	clientSet, ok := completionClientSet(kubeCtx)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), completionTimeout)
	defer cancel()

	list, err := clientSet.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(list.Items))
	for _, ns := range list.Items {
		names = append(names, ns.Name)
	}
	return matching(names, prefix)
}

// ListWorkloadNames returns the names of the Deployments or StatefulSets in a
// namespace, for completing the object name `inject` takes. The kind is the
// same WorkloadKind the subcommand runs with, so `inject statefulset <TAB>`
// cannot offer a Deployment that `inject statefulset` would then fail to find.
func ListWorkloadNames(kubeCtx, namespace string, kind WorkloadKind, prefix string) []string {
	clientSet, ok := completionClientSet(kubeCtx)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), completionTimeout)
	defer cancel()

	var names []string
	switch kind {
	case KindStatefulSet:
		list, err := clientSet.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil
		}
		for _, item := range list.Items {
			names = append(names, item.Name)
		}
	default:
		list, err := clientSet.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil
		}
		for _, item := range list.Items {
			names = append(names, item.Name)
		}
	}
	return matching(names, prefix)
}

// completionClientSet builds a clientset for completion only.
//
// It deliberately does not go through GetKubeConfig: that one caches into a
// package-level variable and logs the failure it cannot return, neither of
// which belongs on a path that runs once per keystroke and must stay silent.
func completionClientSet(kubeCtx string) (kubernetes.Interface, bool) {
	cfg, err := kubeClientConfig(kubeCtx).ClientConfig()
	if err != nil {
		return nil, false
	}
	cfg.Timeout = completionTimeout
	clientSet, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, false
	}
	return clientSet, true
}

// matching keeps the names the user has already started typing and sorts them.
//
// Cobra hands the shell whatever comes back, and only bash filters the list
// again on its own; zsh, fish and PowerShell display it as given. Filtering
// here is what makes the three behave the same way.
func matching(names []string, prefix string) []string {
	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			filtered = append(filtered, name)
		}
	}
	sort.Strings(filtered)
	return filtered
}
