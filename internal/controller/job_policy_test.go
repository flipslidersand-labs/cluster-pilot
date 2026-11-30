package controller

import (
	"context"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	pilotv1 "github.com/flipslidersand/cluster-pilot/api/v1"
)

func TestDesiredJobPolicy_BackoffLimitIsZero(t *testing.T) {
	r := &DataPipelineReconciler{}
	job := r.desiredJob(newTestPipeline(nil), "etl-job")
	if job.Spec.BackoffLimit == nil {
		t.Fatal("BackoffLimit is nil, want 0")
	}
	if got := *job.Spec.BackoffLimit; got != 0 {
		t.Errorf("BackoffLimit = %d, want 0", got)
	}
}

func TestDesiredJobPolicy_ActiveDeadlineSeconds(t *testing.T) {
	r := &DataPipelineReconciler{}
	tests := []struct {
		name    string
		timeout time.Duration
		want    int64
		wantNil bool
	}{
		{name: "sub-second rounds up to 1", timeout: 500 * time.Millisecond, want: 1},
		{name: "90s stays 90", timeout: 90 * time.Second, want: 90},
		{name: "zero is unset", timeout: 0, wantNil: true},
		{name: "negative is unset", timeout: -5 * time.Second, wantNil: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := r.desiredJob(newTestPipeline(&metav1.Duration{Duration: tt.timeout}), "etl-job")
			got := job.Spec.ActiveDeadlineSeconds
			if tt.wantNil {
				if got != nil {
					t.Fatalf("ActiveDeadlineSeconds = %d, want nil", *got)
				}
				return
			}
			if got == nil {
				t.Fatalf("ActiveDeadlineSeconds is nil, want %d", tt.want)
			}
			if *got != tt.want {
				t.Errorf("ActiveDeadlineSeconds = %d, want %d", *got, tt.want)
			}
		})
	}
}

// newDeleteSpyReconciler returns a reconciler whose Delete calls record the
// PropagationPolicy they were given.
func newDeleteSpyReconciler(t *testing.T, policies *[]*metav1.DeletionPropagation, objs ...client.Object) *DataPipelineReconciler {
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
		WithInterceptorFuncs(interceptor.Funcs{
			Delete: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
				o := &client.DeleteOptions{}
				o.ApplyOptions(opts)
				*policies = append(*policies, o.PropagationPolicy)
				return cl.Delete(ctx, obj, opts...)
			},
		}).
		Build()
	return &DataPipelineReconciler{Client: c, Scheme: scheme}
}

func assertBackgroundPolicy(t *testing.T, policies []*metav1.DeletionPropagation) {
	t.Helper()
	if len(policies) != 1 {
		t.Fatalf("Delete calls = %d, want 1", len(policies))
	}
	if policies[0] == nil {
		t.Fatal("PropagationPolicy is nil, want Background")
	}
	if *policies[0] != metav1.DeletePropagationBackground {
		t.Errorf("PropagationPolicy = %q, want %q", *policies[0], metav1.DeletePropagationBackground)
	}
}

func TestCheckTimeout_DeletesJobWithBackgroundPropagation(t *testing.T) {
	p := testPipeline(0)
	p.Spec.Timeout = &metav1.Duration{Duration: time.Second}
	past := metav1.NewTime(time.Now().Add(-time.Minute))
	p.Status.LastRunTime = &past
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: "p-run-1", Namespace: "default"},
		Status:     batchv1.JobStatus{Active: 1},
	}
	var policies []*metav1.DeletionPropagation
	r := newDeleteSpyReconciler(t, &policies, p, job)

	if err := r.checkTimeout(context.Background(), p, job); err != nil {
		t.Fatal(err)
	}
	assertBackgroundPolicy(t, policies)
}

func TestCheckRetry_DeletesJobWithBackgroundPropagation(t *testing.T) {
	p := testPipeline(1)
	p.Status.Runs = 1
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: "p-run-1", Namespace: "default"},
		Status:     batchv1.JobStatus{Failed: 1},
	}
	var policies []*metav1.DeletionPropagation
	r := newDeleteSpyReconciler(t, &policies, p, job)

	retried, err := r.checkRetry(context.Background(), p, job)
	if err != nil {
		t.Fatal(err)
	}
	if !retried {
		t.Fatal("retried = false, want true")
	}
	assertBackgroundPolicy(t, policies)
}
