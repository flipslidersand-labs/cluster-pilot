package controller

import (
	"context"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	pilotv1 "github.com/flipslidersand/cluster-pilot/api/v1"
)

func newTestReconciler(t *testing.T, objs ...client.Object) *DataPipelineReconciler {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := pilotv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objs...).
		WithStatusSubresource(&pilotv1.DataPipeline{}).
		Build()
	return &DataPipelineReconciler{Client: c, Scheme: scheme}
}

func testPipeline(retries int32) *pilotv1.DataPipeline {
	return &pilotv1.DataPipeline{
		ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "default", UID: "uid-1"},
		Spec:       pilotv1.DataPipelineSpec{Image: "busybox", Retries: retries},
	}
}

var testKey = types.NamespacedName{Name: "p", Namespace: "default"}

func reconcileOnce(t *testing.T, r *DataPipelineReconciler) {
	t.Helper()
	if _, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: testKey}); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
}

func listJobs(t *testing.T, r *DataPipelineReconciler) []batchv1.Job {
	t.Helper()
	var jobs batchv1.JobList
	if err := r.List(context.Background(), &jobs, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	return jobs.Items
}

func getPipeline(t *testing.T, r *DataPipelineReconciler) *pilotv1.DataPipeline {
	t.Helper()
	p := &pilotv1.DataPipeline{}
	if err := r.Get(context.Background(), testKey, p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReconcile_FirstRunCreatesExactlyOneJob(t *testing.T) {
	r := newTestReconciler(t, testPipeline(0))
	reconcileOnce(t, r)

	if n := len(listJobs(t, r)); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
	p := getPipeline(t, r)
	if p.Status.Runs != 1 {
		t.Errorf("Runs = %d, want 1", p.Status.Runs)
	}
	if p.Status.Phase != pilotv1.DataPipelineRunning {
		t.Errorf("Phase = %q, want Running", p.Status.Phase)
	}
}

func TestReconcile_SecondReconcileDoesNotCreateMoreJobs(t *testing.T) {
	r := newTestReconciler(t, testPipeline(0))
	reconcileOnce(t, r)
	reconcileOnce(t, r)
	reconcileOnce(t, r)

	if n := len(listJobs(t, r)); n != 1 {
		t.Fatalf("jobs = %d, want 1", n)
	}
}

func TestReconcile_RetryCreatesNewJobAndKeepsRunning(t *testing.T) {
	r := newTestReconciler(t, testPipeline(1))
	reconcileOnce(t, r)

	jobs := listJobs(t, r)
	if len(jobs) != 1 {
		t.Fatalf("jobs = %d, want 1", len(jobs))
	}
	failed := jobs[0].DeepCopy()
	failed.Status.Failed = 1
	if err := r.Status().Update(context.Background(), failed); err != nil {
		t.Fatal(err)
	}

	reconcileOnce(t, r)

	jobs = listJobs(t, r)
	if len(jobs) != 1 {
		t.Fatalf("jobs after retry = %d, want 1", len(jobs))
	}
	if jobs[0].Name == failed.Name {
		t.Errorf("old job %q still present, want a new job", failed.Name)
	}
	p := getPipeline(t, r)
	if p.Status.Phase != pilotv1.DataPipelineRunning {
		t.Errorf("Phase = %q, want Running (must not be overwritten by Failed)", p.Status.Phase)
	}
	if p.Status.Runs != 2 {
		t.Errorf("Runs = %d, want 2", p.Status.Runs)
	}

	// The new job must be found by the next Reconcile (no further creation).
	reconcileOnce(t, r)
	if n := len(listJobs(t, r)); n != 1 {
		t.Fatalf("jobs after extra reconcile = %d, want 1", n)
	}
}
