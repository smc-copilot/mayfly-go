package integration

import "time"

type RuntimeSnapshot struct {
	Available    bool           `json:"available"`
	QueuesError  bool           `json:"queues_error"`
	WorkersError bool           `json:"workers_error"`
	Queues       []RuntimeQueue `json:"queues"`
	Pools        []WorkerPool   `json:"pools"`
	Timestamp    int64          `json:"timestamp"`
}

type RuntimeQueue struct {
	Name      string `json:"name"`
	Pool      string `json:"pool"`
	Weight    int    `json:"weight"`
	Active    int    `json:"active"`
	Pending   int    `json:"pending"`
	Scheduled int    `json:"scheduled"`
	Retry     int    `json:"retry"`
	Archived  int    `json:"archived"`
	Completed int    `json:"completed"`
	Paused    bool   `json:"paused"`
	LatencyMS int64  `json:"latency_ms"`
}

type WorkerPool struct {
	Name            string  `json:"name"`
	Concurrency     int     `json:"concurrency"`
	QueueCount      int     `json:"queue_count"`
	Instances       int     `json:"instances"`
	ClusterCapacity int     `json:"cluster_capacity"`
	Active          int     `json:"active"`
	Utilization     float64 `json:"utilization"`
}

type AuditEvent struct {
	ID        uint64    `json:"id,string"`
	ActorID   string    `json:"actorId"`
	ActorRole string    `json:"actorRole"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Outcome   string    `json:"outcome"`
	CreatedAt time.Time `json:"createdAt"`
}

type AuditPage struct {
	Entries    []AuditEvent `json:"entries"`
	NextCursor uint64       `json:"nextCursor,string"`
}
