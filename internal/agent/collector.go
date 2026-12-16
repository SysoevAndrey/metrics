package agent

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"runtime"
	"sync"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

type collector struct {
	counters map[string]int64
	gauges   map[string]float64
	mu       sync.Mutex
}

func newCollector() *collector {
	return &collector{
		counters: make(map[string]int64),
		gauges:   make(map[string]float64),
	}
}

func (c *collector) CollectRuntime() {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.gauges["Alloc"] = float64(memStats.Alloc)
	c.gauges["BuckHashSys"] = float64(memStats.BuckHashSys)
	c.gauges["Frees"] = float64(memStats.Frees)
	c.gauges["GCCPUFraction"] = float64(memStats.GCCPUFraction)
	c.gauges["GCSys"] = float64(memStats.GCSys)
	c.gauges["HeapAlloc"] = float64(memStats.HeapAlloc)
	c.gauges["HeapIdle"] = float64(memStats.HeapIdle)
	c.gauges["HeapInuse"] = float64(memStats.HeapInuse)
	c.gauges["HeapObjects"] = float64(memStats.HeapObjects)
	c.gauges["HeapReleased"] = float64(memStats.HeapReleased)
	c.gauges["HeapSys"] = float64(memStats.HeapSys)
	c.gauges["LastGC"] = float64(memStats.LastGC)
	c.gauges["Lookups"] = float64(memStats.Lookups)
	c.gauges["MCacheInuse"] = float64(memStats.MCacheInuse)
	c.gauges["MCacheSys"] = float64(memStats.MCacheSys)
	c.gauges["MSpanInuse"] = float64(memStats.MSpanInuse)
	c.gauges["MSpanSys"] = float64(memStats.MSpanSys)
	c.gauges["Mallocs"] = float64(memStats.Mallocs)
	c.gauges["NextGC"] = float64(memStats.NextGC)
	c.gauges["NumForcedGC"] = float64(memStats.NumForcedGC)
	c.gauges["NumGC"] = float64(memStats.NumGC)
	c.gauges["OtherSys"] = float64(memStats.OtherSys)
	c.gauges["PauseTotalNs"] = float64(memStats.PauseTotalNs)
	c.gauges["StackInuse"] = float64(memStats.StackInuse)
	c.gauges["StackSys"] = float64(memStats.StackSys)
	c.gauges["Sys"] = float64(memStats.Sys)
	c.gauges["TotalAlloc"] = float64(memStats.TotalAlloc)

	c.gauges["RandomValue"] = rand.Float64()
	c.counters["PollCount"]++
}

func (c *collector) CollectSystem() error {
	memory, err := mem.VirtualMemory()
	if err != nil {
		return err
	}

	cpus, err := cpu.Percent(0, true)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.gauges["TotalMemory"] = float64(memory.Total)
	c.gauges["FreeMemory"] = float64(memory.Free)

	for i, u := range cpus {
		key := fmt.Sprintf("CPUutilization%d", i+1)
		c.gauges[key] = u
	}

	return nil
}

func (c *collector) GetSnapshot() (map[string]int64, map[string]float64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	countersCopy := make(map[string]int64)
	gaugesCopy := make(map[string]float64)

	maps.Copy(countersCopy, c.counters)
	maps.Copy(gaugesCopy, c.gauges)

	return countersCopy, gaugesCopy
}
