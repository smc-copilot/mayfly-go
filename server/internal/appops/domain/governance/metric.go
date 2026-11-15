package governance

import (
	"errors"
	"math"
	"time"
)

type MetricSample struct {
	Complete   bool
	ObservedAt time.Time
	CPUPercent *float64
}
type MetricView struct {
	Status     string     `json:"status"`
	ObservedAt *time.Time `json:"observedAt,omitempty"`
	CPUPercent *float64   `json:"cpuPercent"`
}

// MetricQuality describes one sampled host CPU measurement, not usage billing.
func MetricQuality(sample MetricSample, now time.Time, maxAge time.Duration) (MetricView, error) {
	out := MetricView{Status: "unknown"}
	if now.IsZero() || maxAge <= 0 {
		return out, errors.New("invalid metric window")
	}
	if !sample.Complete || sample.ObservedAt.IsZero() || sample.ObservedAt.After(now) || sample.CPUPercent == nil {
		return out, nil
	}
	v := *sample.CPUPercent
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
		return out, errors.New("invalid CPU sample")
	}
	timestamp := sample.ObservedAt
	out.ObservedAt = &timestamp
	if !now.Before(timestamp.Add(maxAge)) {
		out.Status = "stale"
		return out, nil
	}
	out.Status = "ready"
	out.CPUPercent = &v
	return out, nil
}
