package datar

import (
	"testing"
	"time"
)

const (
	benchFlushInterval = time.Hour
	benchFlagID        = int64(1)
	benchVariantID     = int64(2)
	benchSegmentID     = int64(10)
	benchKeySpace      = int64(10000)
)

// BenchmarkRecord_ExistingKey measures Record for a key already in the buffer.
func BenchmarkRecord_ExistingKey(b *testing.B) {
	e := &Engine{
		flushInterval: benchFlushInterval,
		closeCh:       make(chan struct{}),
	}
	e.Record(benchFlagID, benchVariantID, benchSegmentID)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Record(benchFlagID, benchVariantID, benchSegmentID)
	}
}

// BenchmarkRecord_NewKeys measures Record across distinct keys (new map entries).
func BenchmarkRecord_NewKeys(b *testing.B) {
	e := &Engine{
		flushInterval: benchFlushInterval,
		closeCh:       make(chan struct{}),
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Record(int64(i), benchVariantID, benchSegmentID)
	}
}

// BenchmarkRecord_KeySpace measures Record across a fixed pool of keys.
func BenchmarkRecord_KeySpace(b *testing.B) {
	e := &Engine{
		flushInterval: benchFlushInterval,
		closeCh:       make(chan struct{}),
	}
	for i := int64(0); i < benchKeySpace; i++ {
		e.Record(i, benchVariantID, benchSegmentID)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Record(int64(i)%benchKeySpace, benchVariantID, benchSegmentID)
	}
}

// BenchmarkRecord_Parallel measures concurrent Record throughput on a hot key.
func BenchmarkRecord_Parallel(b *testing.B) {
	e := &Engine{
		flushInterval: benchFlushInterval,
		closeCh:       make(chan struct{}),
	}
	e.Record(benchFlagID, benchVariantID, benchSegmentID)

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			e.Record(benchFlagID, benchVariantID, benchSegmentID)
		}
	})
}
