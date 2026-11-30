package controller

import (
	"context"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"

	pilotv1 "github.com/flipslidersand/cluster-pilot/api/v1"
)

// scheduledWaiting returns a Schedule pipeline that finished a run and is
// waiting for nextRun, plus the completed Job of that run.
func scheduledWaiting(nextRun time.Time) (*pilotv1.DataPipeline, *batchv1.Job) {
	p := testPipeline(0)
	p.Spec.Schedule = "* * * * *"
	next := metav1.NewTime(nextRun)
	p.Status.Phase = pilotv1.DataPipelinePending
	p.Status.Runs = 0
	p.Status.NextRunTime = &next

	isController := true
	old := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "p-run-1", Namespace: "default",
			Labels: map[string]string{"datapipeline": "p"},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: pilotv1.GroupVersion.String(), Kind: "DataPipeline",
				Name: "p", UID: p.UID, Controller: &isController,
			}},
		},
		Status:    batchv1.JobStatus{Succeeded: 1},
	}
	return p, old
}

func TestSchedule_BeforeNextRunTimeDoesNothing(t *testing.T) {
	p, old := scheduledWaiting(time.Now().Add(10 * time.Minute))
	r := newTestReconciler(t, p, old)

	res, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: testKey})
	if err != nil {
		t.Fatal(err)
	}
	if res.RequeueAfter <= 0 {
		t.Errorf("RequeueAfter = %v, want > 0", res.RequeueAfter)
	}
	if n := len(listJobs(t, r)); n != 1 || listJobs(t, r)[0].Name != "p-run-1" {
		t.Fatalf("jobs = %d, want only the old p-run-1", n)
	}

	rv := getPipeline(t, r).ResourceVersion
	reconcileOnce(t, r)
	got := getPipeline(t, r)
	if got.ResourceVersion != rv {
		t.Errorf("ResourceVersion changed %s -> %s, want no status update", rv, got.ResourceVersion)
	}
	if got.Status.Phase != pilotv1.DataPipelinePending {
		t.Errorf("Phase = %q, want Pending", got.Status.Phase)
	}
}

func TestSchedule_AtNextRunTimeReplacesOldJob(t *testing.T) {
	p, old := scheduledWaiting(time.Now().Add(-time.Minute))
	r := newTestReconciler(t, p, old)
	oldUID := old.UID

	reconcileOnce(t, r)

	jobs := listJobs(t, r)
	if len(jobs) != 1 {
		t.Fatalf("jobs = %d, want 1", len(jobs))
	}
	if jobs[0].Status.Succeeded != 0 || jobs[0].UID != oldUID {
		t.Errorf("job is the stale completed one, want a freshly created Job")
	}
	got := getPipeline(t, r)
	if got.Status.Phase != pilotv1.DataPipelineRunning {
		t.Errorf("Phase = %q, want Running", got.Status.Phase)
	}
	if got.Status.Runs != 1 {
		t.Errorf("Runs = %d, want 1", got.Status.Runs)
	}

	// The new Job must not be mistaken for the finished one.
	reconcileOnce(t, r)
	if n := len(listJobs(t, r)); n != 1 {
		t.Fatalf("jobs after extra reconcile = %d, want 1", n)
	}
	if p := getPipeline(t, r); p.Status.Phase != pilotv1.DataPipelineRunning {
		t.Errorf("Phase = %q, want Running", p.Status.Phase)
	}
}

func TestSchedule_AtNextRunTimeRemovesAllPreviousCycleJobs(t *testing.T) {
	p, run1 := scheduledWaiting(time.Now().Add(-time.Minute))
	run2 := run1.DeepCopy()
	run2.Name = "p-run-2"
	r := newTestReconciler(t, p, run1, run2)

	reconcileOnce(t, r)

	jobs := listJobs(t, r)
	if len(jobs) != 1 || jobs[0].Name != "p-run-1" || jobs[0].Status.Succeeded != 0 {
		t.Fatalf("jobs = %v, want only a fresh p-run-1", jobs)
	}
}
