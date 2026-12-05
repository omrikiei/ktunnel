package k8s

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	testclient "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// controllerWritesFirst makes the fake API server behave like the real one in
// the two ways this race needs.
//
// It refuses an update whose resourceVersion is not the stored one, with the
// Conflict the API server sends. The fake otherwise accepts any write at all,
// so without this a retry that resent the stale object would pass.
//
// And it writes the object itself, once, just before the first update
// arrives -- which is what the StatefulSet and Deployment controllers do to
// status the moment they see a new object, and on every step of a rollout.
//
// It returns the number of updates it refused, so a test can tell that the
// race actually happened rather than passing because it did not.
func controllerWritesFirst(fake *testclient.Clientset, resource string) *int {
	version := 1
	controllerWrote := false
	refused := 0
	fake.PrependReactor("update", resource, func(action k8stesting.Action) (bool, runtime.Object, error) {
		incoming := action.(k8stesting.UpdateAction).GetObject().(metav1.Object)
		gvr := action.GetResource()

		// The tracker, not the clientset: this runs inside the fake's lock.
		stored, err := fake.Tracker().Get(gvr, action.GetNamespace(), incoming.GetName())
		if err != nil {
			return true, nil, err
		}
		storedMeta := stored.(metav1.Object)
		if !controllerWrote {
			controllerWrote = true
			version++
			storedMeta.SetResourceVersion(strconv.Itoa(version))
			if err := fake.Tracker().Update(gvr, stored, action.GetNamespace()); err != nil {
				return true, nil, err
			}
		}

		if incoming.GetResourceVersion() != storedMeta.GetResourceVersion() {
			refused++
			return true, nil, apierrors.NewConflict(gvr.GroupResource(), incoming.GetName(),
				errors.New("the object has been modified; please apply your changes to the latest version and try again"))
		}
		version++
		incoming.SetResourceVersion(strconv.Itoa(version))
		return false, nil, nil // accepted: let the tracker store it
	})
	return &refused
}

// withSidecar is a workload as a previous inject left it.
func withSidecar(obj runtime.Object, image string) runtime.Object {
	sidecar := v1.Container{Name: "ktunnel", Image: image}
	switch o := obj.(type) {
	case *appsv1.StatefulSet:
		o.Spec.Template.Spec.Containers = append(o.Spec.Template.Spec.Containers, sidecar)
	case *appsv1.Deployment:
		o.Spec.Template.Spec.Containers = append(o.Spec.Template.Spec.Containers, sidecar)
	}
	return obj
}

// TestInjectAndEject_SurviveTheControllerWritingFirst is the conflict that
// failed TestInjectStatefulSetEjectsCleanly on kind:
//
//	failed injecting sidecar: statefulset default/itest-sts-eject changed while
//	ktunnel was updating it ... the object has been modified
//
// The test had created the StatefulSet a moment before, and the controller
// wrote its status between ktunnel's read and ktunnel's write. That is not
// contention, and "re-run the command" is the wrong answer to it: it happens
// to anyone who runs `kubectl apply` and then `ktunnel inject`. Eject is worse
// off -- Ctrl+C lands mid-rollout, while the controller is writing status
// every few seconds, and a lost race there left the sidecar behind in a
// workload ktunnel does not own.
//
// The change is a function of the spec, so it applies to the fresher object
// just as well. Both kinds share the path, so both are covered.
func TestInjectAndEject_SurviveTheControllerWritingFirst(t *testing.T) {
	namespace, name, image := "default", "owl-app", "test-image:latest"
	port := 28688
	selector := map[string]string{"app": name}

	for _, c := range []struct {
		kind     WorkloadKind
		resource string
		object   func() runtime.Object
	}{
		{KindStatefulSet, "statefulsets", func() runtime.Object { return appStatefulSet(name, 2, selector) }},
		{KindDeployment, "deployments", func() runtime.Object { return appDeployment(name, 2, selector) }},
	} {
		t.Run(string(c.kind)+"/inject", func(t *testing.T) {
			fake := testclient.NewSimpleClientset(c.object())
			refused := controllerWritesFirst(fake, c.resource)
			svc := fixtureOn(t, fake)

			if _, err := svc.InjectSidecar(&namespace, &name, c.kind, &port, image, PodCredentials{}, make(chan bool, 1), nil); err != nil {
				t.Fatalf("inject failed because the controller wrote the %s first: %v", c.kind, err)
			}
			if *refused == 0 {
				t.Fatal("no update was refused, so this test did not stage the race it is about")
			}
			w, err := svc.getWorkload(context.Background(), c.kind, namespace, name)
			if err != nil {
				t.Fatalf("reading the %s back: %v", c.kind, err)
			}
			sidecars := 0
			for _, container := range w.podSpec.Containers {
				if container.Image == image {
					sidecars++
				}
			}
			if sidecars != 1 {
				t.Errorf("the %s has %d ktunnel containers after inject, want exactly one", c.kind, sidecars)
			}
		})

		t.Run(string(c.kind)+"/eject", func(t *testing.T) {
			// Already injected, rather than injected here first: the
			// controller's one write has to land on the eject.
			fake := testclient.NewSimpleClientset(withSidecar(c.object(), image))
			refused := controllerWritesFirst(fake, c.resource)
			svc := fixtureOn(t, fake)

			if _, err := svc.RemoveSidecar(&namespace, &name, c.kind, image, make(chan bool, 1), nil); err != nil {
				t.Fatalf("eject failed because the controller wrote the %s first, leaving the sidecar in it: %v", c.kind, err)
			}
			if *refused == 0 {
				t.Fatal("no update was refused, so this test did not stage the race it is about")
			}
			w, err := svc.getWorkload(context.Background(), c.kind, namespace, name)
			if err != nil {
				t.Fatalf("reading the %s back: %v", c.kind, err)
			}
			if hasSidecar(*w.podSpec, image) {
				t.Errorf("the sidecar is still in the %s after eject", c.kind)
			}
		})
	}
}

// TestInject_AConflictThatNeverClearsStillStops: retrying is for a controller
// that wrote once, not for a writer that never stops. Something rewriting the
// object faster than ktunnel can (a CD system reconciling it, a second
// ktunnel) has to end in an error that says so, after a bounded number of
// attempts, rather than in a loop.
func TestInject_AConflictThatNeverClearsStillStops(t *testing.T) {
	namespace, name, image := "default", "owl-app", "test-image:latest"
	port := 28688
	fake := testclient.NewSimpleClientset(appStatefulSet(name, 1, map[string]string{"app": name}))

	attempts := 0
	fake.PrependReactor("update", "statefulsets", func(action k8stesting.Action) (bool, runtime.Object, error) {
		attempts++
		return true, nil, apierrors.NewConflict(action.GetResource().GroupResource(), name,
			errors.New("the object has been modified"))
	})
	svc := fixtureOn(t, fake)

	_, err := svc.InjectSidecar(&namespace, &name, KindStatefulSet, &port, image, PodCredentials{}, make(chan bool, 1), nil)
	if err == nil {
		t.Fatal("inject reported success against an object that refused every write")
	}
	if !strings.Contains(err.Error(), "changed while ktunnel was updating it") {
		t.Errorf("the error lost its explanation: %v", err)
	}
	if !apierrors.IsConflict(err) {
		t.Errorf("the error no longer wraps the Conflict, so a caller cannot match on it: %v", err)
	}
	if attempts < 2 || attempts > 10 {
		t.Errorf("made %d attempts; want a retry, and a bounded one", attempts)
	}
}
