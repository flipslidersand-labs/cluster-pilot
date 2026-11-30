package controller

import (
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/metrics"
)

const (
	reconcileTotalName    = "datapipeline_reconcile_total"
	reconcileDurationName = "datapipeline_reconcile_duration_seconds"
)

// gatherCounter returns the value of the named counter in the controller-runtime
// registry and whether the metric family was found.
func gatherCounter(t *testing.T, name string) (float64, bool) {
	t.Helper()
	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, mf := range families {
		if mf.GetName() == name && len(mf.GetMetric()) > 0 {
			return mf.GetMetric()[0].GetCounter().GetValue(), true
		}
	}
	return 0, false
}

func hasFamily(t *testing.T, name string) bool {
	t.Helper()
	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, mf := range families {
		if mf.GetName() == name {
			return true
		}
	}
	return false
}

func TestSetupMetrics_RegistersToControllerRuntimeRegistry(t *testing.T) {
	r := &DataPipelineReconciler{}
	if err := r.SetupMetrics(); err != nil {
		t.Fatalf("SetupMetrics: %v", err)
	}
	for _, name := range []string{reconcileTotalName, reconcileDurationName} {
		if !hasFamily(t, name) {
			t.Errorf("metric %q not found in controller-runtime metrics.Registry", name)
		}
	}
}

func TestSetupMetrics_SecondCallSharesExistingCollectors(t *testing.T) {
	r1 := &DataPipelineReconciler{}
	if err := r1.SetupMetrics(); err != nil {
		t.Fatalf("first SetupMetrics: %v", err)
	}
	r2 := &DataPipelineReconciler{}
	if err := r2.SetupMetrics(); err != nil {
		t.Fatalf("second SetupMetrics must not fail on duplicate registration: %v", err)
	}

	before, _ := gatherCounter(t, reconcileTotalName)
	r2.reconcileTotal.Inc()
	after, ok := gatherCounter(t, reconcileTotalName)
	if !ok {
		t.Fatalf("metric %q not found in metrics.Registry", reconcileTotalName)
	}
	if after != before+1 {
		t.Errorf("Inc on second instance not visible: before=%v after=%v", before, after)
	}
}
