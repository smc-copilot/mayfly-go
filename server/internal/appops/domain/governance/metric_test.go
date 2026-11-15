package governance

import (
	"math"
	"testing"
	"time"
)

func TestMetricQualityUnknownStaleAndMeasuredZero(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	zero := 0.0
	for _, tc := range []struct {
		sample MetricSample
		want   string
		value  bool
	}{
		{MetricSample{}, "unknown", false},
		{MetricSample{Complete: true, ObservedAt: now, CPUPercent: &zero}, "ready", true},
		{MetricSample{Complete: true, ObservedAt: now.Add(-time.Minute), CPUPercent: &zero}, "stale", false},
		{MetricSample{Complete: true, ObservedAt: now.Add(time.Second), CPUPercent: &zero}, "unknown", false},
		{MetricSample{Complete: false, ObservedAt: now, CPUPercent: &zero}, "unknown", false},
	} {
		out, err := MetricQuality(tc.sample, now, time.Minute)
		if err != nil || out.Status != tc.want || (out.CPUPercent != nil) != tc.value {
			t.Fatalf("%+v %v", out, err)
		}
	}
}
func TestMetricQualityRejectsInvalidValuesAndWindow(t *testing.T) {
	now := time.Now()
	bad := math.NaN()
	for _, value := range []float64{bad, -1, 101, math.Inf(1)} {
		if _, err := MetricQuality(MetricSample{Complete: true, ObservedAt: now, CPUPercent: &value}, now, time.Minute); err == nil {
			t.Fatal("invalid value accepted")
		}
	}
	if _, err := MetricQuality(MetricSample{}, now, 0); err == nil {
		t.Fatal("invalid window accepted")
	}
}
