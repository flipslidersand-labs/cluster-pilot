package controller

import (
	"context"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	pilotv1 "github.com/flipslidersand/cluster-pilot/api/v1"
)

func newTestPipeline(timeout *metav1.Duration) *pilotv1.DataPipeline {
	return &pilotv1.DataPipeline{
		ObjectMeta: metav1.ObjectMeta{Name: "etl", Namespace: "data"},
		Spec: pilotv1.DataPipelineSpec{
			Image:   "example.com/etl:1.0",
			Timeout: timeout,
		},
	}
}

func TestDesiredJob_ActiveDeadlineSeconds(t *testing.T) {
	r := &DataPipelineReconciler{}

	job := r.desiredJob(newTestPipeline(&metav1.Duration{Duration: 90 * time.Second}), "etl-job")
	if job.Spec.ActiveDeadlineSeconds == nil {
		t.Fatal("ActiveDeadlineSeconds is nil, want 90")
	}
	if got := *job.Spec.ActiveDeadlineSeconds; got != 90 {
		t.Errorf("ActiveDeadlineSeconds = %d, want 90", got)
	}

	job = r.desiredJob(newTestPipeline(nil), "etl-job")
	if job.Spec.ActiveDeadlineSeconds != nil {
		t.Errorf("ActiveDeadlineSeconds = %d, want nil", *job.Spec.ActiveDeadlineSeconds)
	}
}

func TestDesiredJob_Labels(t *testing.T) {
	r := &DataPipelineReconciler{}
	job := r.desiredJob(newTestPipeline(nil), "etl-job")

	want := map[string]string{
		"app.kubernetes.io/managed-by": "cluster-pilot",
		"datapipeline":                 "etl",
	}
	for k, v := range want {
		if got := job.Labels[k]; got != v {
			t.Errorf("label %q = %q, want %q", k, got, v)
		}
	}
}

func TestDesiredJob_Container(t *testing.T) {
	r := &DataPipelineReconciler{}
	job := r.desiredJob(newTestPipeline(nil), "etl-job")

	podSpec := job.Spec.Template.Spec
	if podSpec.RestartPolicy != corev1.RestartPolicyNever {
		t.Errorf("RestartPolicy = %q, want Never", podSpec.RestartPolicy)
	}
	if len(podSpec.Containers) != 1 {
		t.Fatalf("containers = %d, want 1", len(podSpec.Containers))
	}
	c := podSpec.Containers[0]
	if c.Name != "pipeline" {
		t.Errorf("container name = %q, want pipeline", c.Name)
	}
	if c.Image != "example.com/etl:1.0" {
		t.Errorf("container image = %q, want example.com/etl:1.0", c.Image)
	}
}

func TestDesiredJob_NamespaceAndName(t *testing.T) {
	r := &DataPipelineReconciler{}
	job := r.desiredJob(newTestPipeline(nil), "etl-job")

	if job.Name != "etl-job" {
		t.Errorf("Name = %q, want etl-job", job.Name)
	}
	if job.Namespace != "data" {
		t.Errorf("Namespace = %q, want data", job.Namespace)
	}
}

func newSyncStatusReconciler(t *testing.T, p *pilotv1.DataPipeline) *DataPipelineReconciler {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := pilotv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(p).
		WithStatusSubresource(&pilotv1.DataPipeline{}).
		Build()
	return &DataPipelineReconciler{Client: c, Scheme: scheme}
}

func getSyncedPipeline(t *testing.T, r *DataPipelineReconciler, p *pilotv1.DataPipeline) *pilotv1.DataPipeline {
	t.Helper()
	got := &pilotv1.DataPipeline{}
	key := types.NamespacedName{Namespace: p.Namespace, Name: p.Name}
	if err := r.Get(context.Background(), key, got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSyncStatus_Succeeded(t *testing.T) {
	p := newTestPipeline(nil)
	p.Status.Phase = pilotv1.DataPipelineRunning
	r := newSyncStatusReconciler(t, p)

	job := &batchv1.Job{Status: batchv1.JobStatus{Succeeded: 1}}
	if _, err := r.syncStatus(context.Background(), nil, p, job); err != nil {
		t.Fatal(err)
	}

	got := getSyncedPipeline(t, r, p)
	if got.Status.Phase != pilotv1.DataPipelineSucceeded {
		t.Errorf("Phase = %q, want Succeeded", got.Status.Phase)
	}
	if got.Status.LastSuccessTime == nil {
		t.Error("LastSuccessTime is nil, want set")
	}
	if got.Status.Message != "completed successfully" {
		t.Errorf("Message = %q, want %q", got.Status.Message, "completed successfully")
	}
}

func TestSyncStatus_Failed(t *testing.T) {
	p := newTestPipeline(nil)
	p.Status.Phase = pilotv1.DataPipelineRunning
	r := newSyncStatusReconciler(t, p)

	// The N in the message is Job.Status.Failed (the number of failed Pods),
	// which is separate from Spec.Retries. This pins the current behavior.
	job := &batchv1.Job{Status: batchv1.JobStatus{Failed: 3}}
	if _, err := r.syncStatus(context.Background(), nil, p, job); err != nil {
		t.Fatal(err)
	}

	got := getSyncedPipeline(t, r, p)
	if got.Status.Phase != pilotv1.DataPipelineFailed {
		t.Errorf("Phase = %q, want Failed", got.Status.Phase)
	}
	if got.Status.Message != "failed after 3 attempt(s)" {
		t.Errorf("Message = %q, want %q", got.Status.Message, "failed after 3 attempt(s)")
	}
	if got.Status.LastSuccessTime != nil {
		t.Error("LastSuccessTime is set, want nil")
	}
}

func TestSyncStatus_NoTerminalPods(t *testing.T) {
	p := newTestPipeline(nil)
	p.Status.Phase = pilotv1.DataPipelineRunning
	r := newSyncStatusReconciler(t, p)
	before := getSyncedPipeline(t, r, p)

	job := &batchv1.Job{Status: batchv1.JobStatus{Active: 1}}
	if _, err := r.syncStatus(context.Background(), nil, p, job); err != nil {
		t.Fatal(err)
	}

	after := getSyncedPipeline(t, r, p)
	if after.Status.Phase != pilotv1.DataPipelineRunning {
		t.Errorf("Phase = %q, want Running", after.Status.Phase)
	}
	if after.Status.Message != "" {
		t.Errorf("Message = %q, want empty", after.Status.Message)
	}
	// No Status().Update call means the stored object is untouched.
	if after.ResourceVersion != before.ResourceVersion {
		t.Errorf("ResourceVersion changed: %q -> %q", before.ResourceVersion, after.ResourceVersion)
	}
}
