package classifier

import (
	"testing"
	"time"
)

func TestMetricsRecording(t *testing.T) {
	ResetMetrics()

	RecordPreDuration(10 * time.Millisecond)
	RecordPostDuration(20 * time.Millisecond)
	IncVectorizable()
	IncBlocked()
	IncBlocked()

	snapshot := SnapshotMetrics()
	if snapshot.PreCount != 1 || snapshot.PreDurationTotalMs != 10 {
		t.Fatalf("unexpected pre metrics: %+v", snapshot)
	}
	if snapshot.PostCount != 1 || snapshot.PostDurationTotalMs != 20 {
		t.Fatalf("unexpected post metrics: %+v", snapshot)
	}
	if snapshot.VectorizableTotal != 1 {
		t.Fatalf("expected vectorizable count 1, got %d", snapshot.VectorizableTotal)
	}
	if snapshot.BlockedTotal != 2 {
		t.Fatalf("expected blocked count 2, got %d", snapshot.BlockedTotal)
	}
}
