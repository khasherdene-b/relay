package telemetry

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Business metrics. Labels use small fixed value sets only.
var (
	JobsCreated = promauto.NewCounter(prometheus.CounterOpts{
		Name: "relay_jobs_created_total",
		Help: "Jobs accepted by the API (idempotent retries are not counted).",
	})
	OutboxPublished = promauto.NewCounter(prometheus.CounterOpts{
		Name: "relay_outbox_published_total",
		Help: "Messages sent to the queue by the outbox publisher.",
	})
	OutboxErrors = promauto.NewCounter(prometheus.CounterOpts{
		Name: "relay_outbox_errors_total",
		Help: "Failed outbox publish attempts.",
	})
	Deliveries = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "relay_deliveries_total",
		Help: "Queue deliveries handled by the worker, by outcome.",
	}, []string{"outcome"}) // applied | duplicate | failed | unreadable | unknown_job
	ApplySeconds = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "relay_apply_seconds",
		Help:    "Time to apply one delivery, including the database transaction.",
		Buckets: prometheus.DefBuckets,
	})
	Webhooks = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "relay_webhooks_total",
		Help: "Receipt webhook attempts, by result.",
	}, []string{"result"}) // delivered | retry | failed
	HousekeepingDeleted = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "relay_housekeeping_deleted_total",
		Help: "Rows removed by retention, by table.",
	}, []string{"table"})
)

// Gauges sampled by housekeeping, for dashboards and alerts.
var (
	QueueMessages = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "relay_queue_messages",
		Help: "Approximate messages in the job queue and DLQ, by state.",
	}, []string{"queue", "state"}) // queue: jobs | dlq; state: visible | in_flight
	OutboxPending = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "relay_outbox_pending",
		Help: "Committed jobs not yet published to the queue.",
	})
	ReceiptsPending = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "relay_receipts_pending",
		Help: "Receipt webhooks waiting to be delivered.",
	})
)

// HTTP metrics.
var (
	HTTPRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "relay_http_requests_total",
		Help: "HTTP requests by method, route pattern and status.",
	}, []string{"method", "route", "status"})
	HTTPSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "relay_http_request_seconds",
		Help:    "HTTP request latency by method and route pattern.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})
)
