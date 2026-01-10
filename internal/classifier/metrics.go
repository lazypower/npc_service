package classifier

import (
	"sync/atomic"
	"time"
)

type MetricsSnapshot struct {
	PreDurationTotalMs  int64
	PreCount            int64
	PostDurationTotalMs int64
	PostCount           int64
	VectorizableTotal   int64
	BlockedTotal        int64
}

var (
	preDurationTotalMs  int64
	preCount            int64
	postDurationTotalMs int64
	postCount           int64
	vectorizableTotal   int64
	blockedTotal        int64
)

func RecordPreDuration(duration time.Duration) {
	atomic.AddInt64(&preDurationTotalMs, duration.Milliseconds())
	atomic.AddInt64(&preCount, 1)
}

func RecordPostDuration(duration time.Duration) {
	atomic.AddInt64(&postDurationTotalMs, duration.Milliseconds())
	atomic.AddInt64(&postCount, 1)
}

func IncVectorizable() {
	atomic.AddInt64(&vectorizableTotal, 1)
}

func IncBlocked() {
	atomic.AddInt64(&blockedTotal, 1)
}

func SnapshotMetrics() MetricsSnapshot {
	return MetricsSnapshot{
		PreDurationTotalMs:  atomic.LoadInt64(&preDurationTotalMs),
		PreCount:            atomic.LoadInt64(&preCount),
		PostDurationTotalMs: atomic.LoadInt64(&postDurationTotalMs),
		PostCount:           atomic.LoadInt64(&postCount),
		VectorizableTotal:   atomic.LoadInt64(&vectorizableTotal),
		BlockedTotal:        atomic.LoadInt64(&blockedTotal),
	}
}

func ResetMetrics() {
	atomic.StoreInt64(&preDurationTotalMs, 0)
	atomic.StoreInt64(&preCount, 0)
	atomic.StoreInt64(&postDurationTotalMs, 0)
	atomic.StoreInt64(&postCount, 0)
	atomic.StoreInt64(&vectorizableTotal, 0)
	atomic.StoreInt64(&blockedTotal, 0)
}
