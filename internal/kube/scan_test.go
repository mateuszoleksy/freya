package kube

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func svc(ns, name string, port int32) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{"app": name},
			Ports:    []corev1.ServicePort{{Port: port, Protocol: corev1.ProtocolTCP}},
		},
	}
}

func pod(ns, name, app string, ready bool) *corev1.Pod {
	cond := corev1.ConditionFalse
	if ready {
		cond = corev1.ConditionTrue
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, Labels: map[string]string{"app": app}},
		Status: corev1.PodStatus{
			Phase:      corev1.PodRunning,
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: cond}},
		},
	}
}

func TestScanCountsPodsAndSkipsForbiddenNamespaces(t *testing.T) {
	set := fake.NewClientset(
		svc("default", "api", 8080),
		svc("default", "db", 5432),
		svc("secret", "vault", 8200),
		pod("default", "api-1", "api", true),
		pod("default", "api-2", "api", false),
		pod("other", "api-x", "api", true), // other namespace: must not count
	)
	set.PrependReactor("list", "services", func(a k8stesting.Action) (bool, runtime.Object, error) {
		if a.GetNamespace() == "secret" {
			return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "services"}, "", nil)
		}
		return false, nil, nil
	})
	c := &Client{Set: set}

	res, err := c.Scan(context.Background(), []string{"default", "secret"})
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(res.Targets) != 2 {
		t.Fatalf("targets = %+v", res.Targets)
	}
	api, db := res.Targets[0], res.Targets[1]
	if api.Ready != 1 || api.Running != 2 {
		t.Errorf("api: ready %d/%d, want 1/2", api.Ready, api.Running)
	}
	if db.Ready != 0 || db.Running != 0 {
		t.Errorf("db: ready %d/%d, want 0/0", db.Ready, db.Running)
	}
	if len(res.Skipped) != 1 {
		t.Errorf("skipped = %v, want the forbidden namespace", res.Skipped)
	}

	// Every namespace forbidden: that is an error, not an empty result.
	if _, err := c.Scan(context.Background(), []string{"secret"}); err == nil {
		t.Error("Scan of only a forbidden namespace: want error")
	}
}
