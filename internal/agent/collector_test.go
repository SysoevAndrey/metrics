package agent

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
)

func Test_collector_CollectRuntime(t *testing.T) {
	callCount := 4
	metrics := map[string]struct{}{
		"Alloc":         {},
		"BuckHashSys":   {},
		"Frees":         {},
		"GCCPUFraction": {},
		"GCSys":         {},
		"HeapAlloc":     {},
		"HeapIdle":      {},
		"HeapInuse":     {},
		"HeapObjects":   {},
		"HeapReleased":  {},
		"HeapSys":       {},
		"LastGC":        {},
		"Lookups":       {},
		"MCacheInuse":   {},
		"MCacheSys":     {},
		"MSpanInuse":    {},
		"MSpanSys":      {},
		"Mallocs":       {},
		"NextGC":        {},
		"NumForcedGC":   {},
		"NumGC":         {},
		"OtherSys":      {},
		"PauseTotalNs":  {},
		"StackInuse":    {},
		"StackSys":      {},
		"Sys":           {},
		"TotalAlloc":    {},
		"RandomValue":   {},
	}

	c := newCollector()

	for range callCount {
		c.CollectRuntime()
	}

	assert.Equal(t, callCount, int(c.counters["PollCount"]))
	assert.Equal(t, len(metrics), len(c.gauges))

	for metric := range metrics {
		_, ok := c.gauges[metric]
		assert.True(t, ok, "Missing metric: %s", metric)
	}
}

func Test_collector_CollectSystem(t *testing.T) {
	metrics := map[string]struct{}{
		"TotalMemory": {},
		"FreeMemory":  {},
	}

	c := newCollector()
	c.CollectSystem()

	assert.Equal(t, len(metrics)+runtime.NumCPU(), len(c.gauges))

	for metric := range metrics {
		_, ok := c.gauges[metric]
		assert.True(t, ok, "Missing metric: %s", metric)
	}
}

func Test_collector_GetSnapshot(t *testing.T) {
	c := newCollector()

	c.CollectRuntime()
	counters, gauges := c.GetSnapshot()

	assert.EqualValues(t, c.counters, counters)
	assert.EqualValues(t, c.gauges, gauges)

	assert.NotEqual(t, reflect.ValueOf(c.counters).Pointer(), reflect.ValueOf(counters).Pointer())
	assert.NotEqual(t, reflect.ValueOf(c.gauges).Pointer(), reflect.ValueOf(gauges).Pointer())

	c.CollectRuntime()

	assert.NotEqualValues(t, c.counters, counters)
	assert.NotEqualValues(t, c.gauges, gauges)
}
