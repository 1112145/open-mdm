package api

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/1112145/open-mdm/internal/store"
)

// Metrics collects numbers for Prometheus.
type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.HistogramVec
}

func NewMetrics(s *store.Store) *Metrics {
	m := &Metrics{registry: prometheus.NewRegistry(), requests: prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "mdm_http_request_seconds", Help: "Time to answer a request.",
		Buckets: []float64{.001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 10},
	}, []string{"route", "status"})}
	m.registry.MustRegister(m.requests, collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}), &gauges{store: s})
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (m *Metrics) measure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		// The route pattern, never the address: addresses hold ids and names.
		m.requests.WithLabelValues(r.Pattern, strconv.Itoa(max(sw.status, 200))).Observe(time.Since(start).Seconds())
	})
}

type gauges struct{ store *store.Store }

var (
	loadedDesc  = prometheus.NewDesc("mdm_records_loaded_total", "Source records processed by this process.", nil, nil)
	jobsDesc    = prometheus.NewDesc("mdm_jobs_open", "Jobs queued or running.", nil, nil)
	failedDesc  = prometheus.NewDesc("mdm_jobs_failed_last_day", "Jobs that failed in the last 24 hours.", nil, nil)
	reviewsDesc = prometheus.NewDesc("mdm_reviews_pending", "Pairs waiting for a person.", nil, nil)
	backlogDesc = prometheus.NewDesc("mdm_webhook_backlog", "Events the slowest active webhook still has to receive.", nil, nil)
)

func (g *gauges) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{loadedDesc, jobsDesc, failedDesc, reviewsDesc, backlogDesc} {
		ch <- d
	}
}

func (g *gauges) Collect(ch chan<- prometheus.Metric) {
	ch <- prometheus.MustNewConstMetric(loadedDesc, prometheus.CounterValue, float64(g.store.Loaded()))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	v, err := g.store.Gauges(ctx)
	if err != nil {
		slog.Error("collect metrics", "error", err)
		return
	}
	for d, n := range map[*prometheus.Desc]int64{jobsDesc: v.OpenJobs, failedDesc: v.FailedJobs, reviewsDesc: v.PendingReviews, backlogDesc: v.WebhookBacklog} {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, float64(n))
	}
}
