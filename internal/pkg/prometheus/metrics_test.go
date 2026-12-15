package prometheus

import (
	"testing"
	"time"

	clientprom "github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

func TestRecordRequestArbitraryLabels(t *testing.T) {
	RecordRequest(map[string]string{"status": "ok", "method": "ping", "tool": "echo"}, 50*time.Millisecond)

	families, err := clientprom.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, family := range families {
		name := family.GetName()
		if name != requestsName && name != latencyName {
			continue
		}
		found := false
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if label.GetName() == "tool" && label.GetValue() == "echo" {
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("family %q missing arbitrary label tool=echo", name)
		}
	}
}

func TestRecordOtherMetricFamilies(t *testing.T) {
	labels := map[string]string{"tool": "echo"}

	before := metricWithLabels(t, "test_tools_total", labels)
	RecordCounter("test_tools_total", "Test tool counter.", labels)
	after := metricWithLabels(t, "test_tools_total", labels)
	if after == nil {
		t.Fatalf("test_tools_total missing for labels %v", labels)
	}
	want := 1.0
	if before != nil {
		want = before.GetCounter().GetValue() + 1
	}
	if after.GetCounter().GetValue() != want {
		t.Fatalf("test_tools_total = %v, want %v", after.GetCounter().GetValue(), want)
	}

	hBefore := metricWithLabels(t, "test_tool_duration_seconds", labels)
	RecordHistogram("test_tool_duration_seconds", "Test tool latency.", labels, 0.25)
	hAfter := metricWithLabels(t, "test_tool_duration_seconds", labels)
	if hAfter == nil {
		t.Fatalf("test_tool_duration_seconds missing for labels %v", labels)
	}
	hWant := uint64(1)
	if hBefore != nil {
		hWant = hBefore.GetHistogram().GetSampleCount() + 1
	}
	if hAfter.GetHistogram().GetSampleCount() != hWant {
		t.Fatalf("test_tool_duration_seconds samples = %v, want %v", hAfter.GetHistogram().GetSampleCount(), hWant)
	}
}

func TestRecordToolLatency(t *testing.T) {
	labels := map[string]string{"name": "echo", "success": "true", "tool": "echo"}

	before := metricWithLabels(t, toolLatencyName, labels)
	RecordToolLatency(labels, 250*time.Millisecond)
	after := metricWithLabels(t, toolLatencyName, labels)
	if after == nil {
		t.Fatalf("%q missing for labels %v", toolLatencyName, labels)
	}

	wantCount := uint64(1)
	if before != nil {
		wantCount = before.GetHistogram().GetSampleCount() + 1
	}
	if got := after.GetHistogram().GetSampleCount(); got != wantCount {
		t.Fatalf("%q samples = %v, want %v", toolLatencyName, got, wantCount)
	}

	beforeSum := 0.0
	if before != nil {
		beforeSum = before.GetHistogram().GetSampleSum()
	}
	if diff := after.GetHistogram().GetSampleSum() - beforeSum; diff < 0.25-1e-9 || diff > 0.25+1e-9 {
		t.Fatalf("%q sum grew by %v, want 0.25; elapsed must be recorded in seconds", toolLatencyName, diff)
	}
}

func TestMergeLabels(t *testing.T) {
	base := map[string]string{"status": "ok", "method": "ping"}
	extra := map[string]string{"method": "call", "tool": "echo"}

	merged := MergeLabels(base, extra)
	want := map[string]string{"status": "ok", "method": "call", "tool": "echo"}
	if len(merged) != len(want) {
		t.Fatalf("MergeLabels = %v, want %v", merged, want)
	}
	for name, value := range want {
		if merged[name] != value {
			t.Fatalf("MergeLabels[%q] = %q, want %q", name, merged[name], value)
		}
	}
	if base["method"] != "ping" {
		t.Fatalf("MergeLabels mutated base: %v", base)
	}
}

func metricWithLabels(t *testing.T, family string, want map[string]string) *dto.Metric {
	t.Helper()
	families, err := clientprom.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	for _, metricFamily := range families {
		if metricFamily.GetName() != family {
			continue
		}
		for _, metric := range metricFamily.GetMetric() {
			if hasLabels(metric, want) {
				return metric
			}
		}
	}
	return nil
}

func hasLabels(metric *dto.Metric, want map[string]string) bool {
	for name, value := range want {
		found := false
		for _, label := range metric.GetLabel() {
			if label.GetName() == name && label.GetValue() == value {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
