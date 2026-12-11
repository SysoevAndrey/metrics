package agent

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	models "github.com/SysoevAndrey/metrics/internal/model"
	"github.com/SysoevAndrey/metrics/internal/service/crypto"
	"github.com/go-resty/resty/v2"
)

type requestMode int

const (
	batch requestMode = iota
	sequential
)

type job struct {
	body    []byte
	path    string
	metrics []models.Metrics
}

type Agent struct {
	pollInterval   time.Duration
	reportInterval time.Duration
	key            string
	host           string
	mode           requestMode
	rateLimit      int
	mu             sync.Mutex
	client         *resty.Client
}

type clientConfig struct {
	timeout      time.Duration
	retryCount   int
	retryMaxWait time.Duration
	retryStep    time.Duration
}

type APIError struct {
	StatusCode int
}

func (ae *APIError) Error() string {
	return fmt.Sprintf("status: %d", ae.StatusCode)
}

func NewAgent(pollInterval, reportInterval time.Duration, key, host string, rateLimit int) *Agent {
	return &Agent{
		pollInterval:   pollInterval,
		reportInterval: reportInterval,
		key:            key,
		host:           host,
		mode:           batch,
		rateLimit:      rateLimit,
		client:         resty.New(),
	}
}

func (a *Agent) Run() error {
	var wg sync.WaitGroup
	collector := newCollector()

	a.setupClient(clientConfig{
		timeout:      200 * time.Millisecond,
		retryCount:   3,
		retryMaxWait: 5 * time.Second,
		retryStep:    time.Second,
	})

	jobs := make(chan job, 1024)

	a.startWorkers(&wg, jobs)

	wg.Go(func() {
		ticker := time.NewTicker(a.pollInterval)
		for range ticker.C {
			collector.CollectRuntime()
		}
	})

	wg.Go(func() {
		ticker := time.NewTicker(a.pollInterval)
		for range ticker.C {
			err := collector.CollectSystem()
			if err != nil {
				log.Println(err)
			}
		}
	})

	wg.Go(func() {
		ticker := time.NewTicker(a.reportInterval)
		for range ticker.C {
			counters, gauges := collector.GetSnapshot()
			a.enqueueMetrics(jobs, counters, gauges)
		}
	})

	wg.Wait()

	return nil
}

func (a *Agent) setupClient(config clientConfig) {
	a.client.
		SetBaseURL("http://" + a.host).
		SetTimeout(config.timeout).
		SetRetryCount(config.retryCount).
		SetRetryMaxWaitTime(config.retryMaxWait).
		SetRetryAfter(func(c *resty.Client, r *resty.Response) (time.Duration, error) {
			return 2*time.Duration(r.Request.Attempt)*config.retryStep - config.retryStep, nil
		}).
		AddRetryCondition(func(r *resty.Response, err error) bool {
			return err != nil || r.StatusCode() >= http.StatusInternalServerError
		})
}

func (a *Agent) enqueueMetrics(ch chan<- job, counters map[string]int64, gauges map[string]float64) {
	metrics := make([]models.Metrics, 0, len(counters)+len(gauges))

	for name, value := range counters {
		metrics = append(metrics, models.Metrics{ID: name, MType: models.Counter, Delta: &value})
	}

	for name, value := range gauges {
		metrics = append(metrics, models.Metrics{ID: name, MType: models.Gauge, Value: &value})
	}

	a.mu.Lock()
	mode := a.mode
	a.mu.Unlock()

	switch mode {
	case batch:
		a.enqueueBatch(ch, metrics)
	case sequential:
		a.enqueueSequential(ch, metrics)
	default:
		log.Printf("unknown mode: %d", mode)
	}
}

func (a *Agent) enqueueBatch(ch chan<- job, metrics []models.Metrics) {
	if len(metrics) == 0 {
		log.Println("skipping request: metrics empty")
		return
	}

	body, err := compressBody(metrics)
	if err != nil {
		log.Printf("failed to compress metrics: %v", err)
		return
	}

	ch <- job{
		path:    "/updates",
		body:    body,
		metrics: metrics,
	}
}

func (a *Agent) enqueueSequential(ch chan<- job, metrics []models.Metrics) {
	for _, metric := range metrics {
		body, err := compressBody(metric)
		if err != nil {
			log.Printf("failed to compress metrics: %v", err)
			continue
		}
		ch <- job{
			path: "/update",
			body: body,
		}
	}
}

func (a *Agent) sendRequest(path string, body []byte) error {
	req := a.client.R().
		SetHeader("Content-Type", "application/json").
		SetHeader("Content-Encoding", "gzip").
		SetHeader("Idempotency-Key", rand.Text()).
		SetBody(body)

	if len(a.key) > 0 {
		hash, err := crypto.Hash(body, a.key)
		if err != nil {
			return fmt.Errorf("failed to create hash: %w", err)
		}

		req.SetHeader("HashSHA256", hash)
	}

	resp, err := req.Post(path)

	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	if resp.IsError() {
		return fmt.Errorf("request error: %w", &APIError{StatusCode: resp.StatusCode()})
	}
	return nil
}

func (a *Agent) startWorkers(wg *sync.WaitGroup, jobs <-chan job) {
	for range a.rateLimit {
		wg.Go(func() {
			a.worker(jobs)
		})
	}
}

func (a *Agent) worker(jobs <-chan job) {
	for j := range jobs {
		err := a.sendRequest(j.path, j.body)

		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound && j.path == "/updates" {
			log.Println("got 404 error. switching to sequential mode")
			a.mu.Lock()
			a.mode = sequential
			a.mu.Unlock()

			for _, m := range j.metrics {
				body, err := compressBody(m)
				if err != nil {
					log.Printf("failed to compress metrics: %v", err)
					continue
				}
				err = a.sendRequest("/update", body)
				if err != nil {
					log.Println(err)
				}
			}
		}
		if err != nil {
			log.Println(err)
		}
	}
}

func compressBody(body any) ([]byte, error) {
	bodyRaw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	buf := bytes.NewBuffer(nil)
	zw := gzip.NewWriter(buf)
	if _, err = zw.Write(bodyRaw); err != nil {
		return nil, err
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
