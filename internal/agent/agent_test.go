package agent

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	models "github.com/SysoevAndrey/metrics/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testClientConfig = clientConfig{
	timeout:      200 * time.Millisecond,
	retryCount:   3,
	retryMaxWait: time.Second,
	retryStep:    10 * time.Millisecond,
}

func TestAgent_enqueueMetrics(t *testing.T) {
	tests := []struct {
		name              string
		gauges            map[string]float64
		counters          map[string]int64
		mode              requestMode
		wantChannelLength int
	}{
		{
			name:              "sends all metrics sequentially",
			gauges:            map[string]float64{"Alloc": 17.03},
			counters:          map[string]int64{"PollCount": 42},
			mode:              sequential,
			wantChannelLength: 2,
		},
		{
			name:              "sends all metrics using batch",
			gauges:            map[string]float64{"Alloc": 17.03},
			counters:          map[string]int64{"PollCount": 42},
			mode:              batch,
			wantChannelLength: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent := NewAgent(0, 0, "", "", 2)
			agent.setupClient(testClientConfig)

			ch := make(chan job, 10)
			agent.mode = tt.mode
			agent.enqueueMetrics(ch, tt.counters, tt.gauges)

			assert.Equal(t, tt.wantChannelLength, len(ch))
		})
	}
}

func TestAgent_sendRequest(t *testing.T) {
	tests := []struct {
		name       string
		failCount  int
		failStatus int
		wantErr    bool
		wantCalls  int
	}{
		{name: "ok without retry", failCount: 0, failStatus: 0, wantErr: false, wantCalls: 1},
		{name: "retry after 500, then ok", failCount: 1, failStatus: 500, wantErr: false, wantCalls: 2},
		{name: "throws error after retries", failCount: 4, failStatus: 500, wantErr: true, wantCalls: 4},
		{name: "4xx is not retried", failCount: 1, failStatus: 400, wantErr: true, wantCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls int
			keys := []string{}

			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				keys = append(keys, r.Header.Get("Idempotency-Key"))
				if calls <= tt.failCount {
					w.WriteHeader(tt.failStatus)
					return
				}
				w.WriteHeader(http.StatusOK)
			}))
			defer ts.Close()

			host, found := strings.CutPrefix(ts.URL, "http://")
			require.True(t, found)

			agent := NewAgent(0, 0, "", host, 2)
			agent.setupClient(testClientConfig)
			err := agent.sendRequest("/", []byte{})

			assert.Equal(t, tt.wantCalls, calls)
			assert.Len(t, keys, tt.wantCalls)

			key := keys[0]
			assert.NotEmpty(t, key)
			for i := 1; i < len(keys); i++ {
				assert.Equal(t, key, keys[i])
			}

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}

	t.Run("changes key between requests", func(t *testing.T) {
		keys := []string{}

		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			keys = append(keys, r.Header.Get("Idempotency-Key"))
			w.WriteHeader(http.StatusOK)
		}))
		defer ts.Close()

		host, found := strings.CutPrefix(ts.URL, "http://")
		require.True(t, found)

		agent := NewAgent(0, 0, "", host, 2)
		agent.setupClient(testClientConfig)

		err := agent.sendRequest("/", []byte{})
		require.NoError(t, err)
		err = agent.sendRequest("/", []byte{})
		require.NoError(t, err)

		assert.Len(t, keys, 2)
		assert.NotEqual(t, keys[0], keys[1])
	})
}

func TestAgent_worker(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantMode   requestMode
		wantCalls  int
	}{
		{name: "sends request", statusCode: 200, wantMode: batch, wantCalls: 1},
		{name: "switches mode on 404 error", statusCode: 404, wantMode: sequential, wantCalls: 3},
		{name: "doesn't switch mode on 500 error", statusCode: 500, wantMode: batch, wantCalls: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(tt.statusCode)
			}))
			defer ts.Close()

			host, found := strings.CutPrefix(ts.URL, "http://")
			require.True(t, found)

			agent := NewAgent(0, 0, "", host, 2)
			agent.setupClient(testClientConfig)

			ch := make(chan job, 10)
			metrics := []models.Metrics{
				{ID: "Alloc", MType: "gauge", Value: new(17.03)},
				{ID: "TotalMemory", MType: "gauge", Value: new(14567382.37)},
			}
			agent.enqueueBatch(ch, metrics)
			close(ch)

			agent.worker(ch)

			assert.Equal(t, tt.wantMode, agent.mode)
			assert.Equal(t, tt.wantCalls, calls)
		})
	}
}

func TestAgent_startWorkers(t *testing.T) {
	var maxRequests atomic.Int32
	var currentRequests atomic.Int32
	var totalRequests atomic.Int32

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		totalRequests.Add(1)
		c := currentRequests.Add(1)
		m := maxRequests.Load()

		if m < c {
			maxRequests.CompareAndSwap(m, c)
		}

		time.Sleep(20 * time.Millisecond)
		w.WriteHeader(http.StatusOK)

		currentRequests.Add(-1)
	}))
	defer ts.Close()

	host, found := strings.CutPrefix(ts.URL, "http://")
	require.True(t, found)

	agent := NewAgent(0, 0, "", host, 3)
	agent.setupClient(testClientConfig)

	ch := make(chan job, 1024)

	var wg sync.WaitGroup

	agent.startWorkers(&wg, ch)

	for range agent.rateLimit * 10 {
		ch <- job{
			path: "/update",
			body: []byte("payload"),
		}
	}
	close(ch)

	wg.Wait()

	assert.Equal(t, maxRequests.Load(), int32(agent.rateLimit))
	assert.Equal(t, int32(agent.rateLimit*10), totalRequests.Load())
}
