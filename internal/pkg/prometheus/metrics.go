package prometheus

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

const (
	requestsName    = "mcp_requests_total"
	requestsHelp    = "Requests handled over stdio."
	latencyName     = "mcp_request_duration_seconds"
	latencyHelp     = "Time spent handling a request."
	toolLatencyName = "mcp_tool_duration_seconds"
	toolLatencyHelp = "Time spent running a tool."
)

// collector holds per-family, per-label-set counter values and histogram
// state. It is registered with the default registry, so the /metrics
// endpoint serves every family that has been recorded.
var collector = newCollector()

// RecordRequest counts one handled request and observes its latency.
// labels carries every label dimension with arbitrary keys; the caller
// decides what belongs in the map.
func RecordRequest(labels Labels, elapsed time.Duration) {
	collector.counter(requestsName, requestsHelp, labels, 1)
	collector.histogram(latencyName, latencyHelp, labels, elapsed.Seconds())
}

// RecordToolLatency observes how long a single tool handler ran. labels
// carries every label dimension with arbitrary keys; the caller decides
// what belongs in the map.
func RecordToolLatency(labels Labels, elapsed time.Duration) {
	collector.histogram(toolLatencyName, toolLatencyHelp, labels, elapsed.Seconds())
}

// RecordCounter increments the named counter family by one for the given
// labels. The family is created on first use; keep help stable per name.
func RecordCounter(name, help string, labels Labels) {
	collector.counter(name, help, labels, 1)
}

// RecordHistogram observes value in the named histogram family for the
// given labels. The family is created on first use; keep help stable
// per name.
func RecordHistogram(name, help string, labels Labels, value float64) {
	collector.histogram(name, help, labels, value)
}

// MergeLabels returns a new map combining base and extra, where extra
// wins on duplicate keys. It lets a shared label set be attached to
// another set without mutating either input.
func MergeLabels(base, extra Labels) Labels {
	merged := make(Labels, len(base)+len(extra))
	for name, value := range base {
		merged[name] = value
	}
	for name, value := range extra {
		merged[name] = value
	}
	return merged
}

func newCollector() *requestCollector {
	c := &requestCollector{
		descs:      map[string]*prometheus.Desc{},
		counters:   map[string]map[string]*counterEntry{},
		histograms: map[string]map[string]*histogramEntry{},
	}
	if err := prometheus.Register(c); err != nil {
		panic(fmt.Sprintf("registering request collector: %v", err))
	}
	return c
}

type requestCollector struct {
	mu         sync.Mutex
	descs      map[string]*prometheus.Desc
	counters   map[string]map[string]*counterEntry
	histograms map[string]map[string]*histogramEntry
}

type counterEntry struct {
	labels []*dto.LabelPair
	value  float64
}

type histogramEntry struct {
	labels  []*dto.LabelPair
	buckets map[float64]uint64
	sum     float64
	count   uint64
}

func (c *requestCollector) counter(family, help string, labels Labels, delta float64) {
	key, pairs := canonicalLabels(labels)
	c.mu.Lock()
	defer c.mu.Unlock()

	fam, ok := c.counters[family]
	if !ok {
		fam = map[string]*counterEntry{}
		c.counters[family] = fam
		c.descs[family] = prometheus.NewDesc(family, help, nil, nil)
	}
	entry, ok := fam[key]
	if !ok {
		entry = &counterEntry{labels: pairs}
		fam[key] = entry
	}
	entry.value += delta
}

func (c *requestCollector) histogram(family, help string, labels Labels, value float64) {
	key, pairs := canonicalLabels(labels)
	c.mu.Lock()
	defer c.mu.Unlock()

	fam, ok := c.histograms[family]
	if !ok {
		fam = map[string]*histogramEntry{}
		c.histograms[family] = fam
		c.descs[family] = prometheus.NewDesc(family, help, nil, nil)
	}
	entry, ok := fam[key]
	if !ok {
		entry = &histogramEntry{labels: pairs, buckets: map[float64]uint64{}}
		fam[key] = entry
	}
	for _, bound := range prometheus.DefBuckets {
		if value <= bound {
			entry.buckets[bound]++
		}
	}
	entry.sum += value
	entry.count++
}

func (c *requestCollector) Describe(ch chan<- *prometheus.Desc) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, desc := range c.descs {
		ch <- desc
	}
}

func (c *requestCollector) Collect(ch chan<- prometheus.Metric) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for family, fam := range c.counters {
		for _, entry := range fam {
			ch <- &collectedMetric{
				desc:    c.descs[family],
				labels:  entry.labels,
				counter: entry.value,
			}
		}
	}
	for family, fam := range c.histograms {
		for _, entry := range fam {
			bounds := sortedBounds(entry.buckets)
			ch <- &collectedMetric{
				desc:      c.descs[family],
				histogram: true,
				labels:    entry.labels,
				bounds:    bounds,
				counts:    cumulativeCounts(entry.buckets, bounds),
				sum:       entry.sum,
				count:     entry.count,
			}
		}
	}
}

// canonicalLabels serializes a label map into a stable map key and sorted
// protobuf label pairs, so identical label sets share one entry.
func canonicalLabels(labels Labels) (string, []*dto.LabelPair) {
	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}
	sort.Strings(names)

	var key strings.Builder
	pairs := make([]*dto.LabelPair, 0, len(names))
	for i, name := range names {
		value := labels[name]
		if i > 0 {
			key.WriteByte('\x00')
		}
		key.WriteString(name)
		key.WriteByte('=')
		key.WriteString(value)
		pairs = append(pairs, &dto.LabelPair{Name: &name, Value: &value})
	}
	return key.String(), pairs
}

func sortedBounds(buckets map[float64]uint64) []float64 {
	bounds := make([]float64, 0, len(buckets))
	for bound := range buckets {
		bounds = append(bounds, bound)
	}
	sort.Float64s(bounds)
	return bounds
}

func cumulativeCounts(buckets map[float64]uint64, bounds []float64) []uint64 {
	counts := make([]uint64, len(bounds))
	var running uint64
	for i, bound := range bounds {
		running += buckets[bound]
		counts[i] = running
	}
	return counts
}

// collectedMetric is a prometheus.Metric carrying arbitrary label pairs,
// since the standard vec metrics require fixed label names.
type collectedMetric struct {
	desc      *prometheus.Desc
	histogram bool
	labels    []*dto.LabelPair
	counter   float64
	bounds    []float64
	counts    []uint64
	sum       float64
	count     uint64
}

func (m *collectedMetric) Desc() *prometheus.Desc {
	return m.desc
}

func (m *collectedMetric) Write(target *dto.Metric) error {
	target.Label = m.labels
	if m.histogram {
		buckets := make([]*dto.Bucket, len(m.bounds))
		for i, bound := range m.bounds {
			upper := bound
			cumulative := m.counts[i]
			buckets[i] = &dto.Bucket{UpperBound: &upper, CumulativeCount: &cumulative}
		}
		sum := m.sum
		total := m.count
		target.Histogram = &dto.Histogram{Bucket: buckets, SampleSum: &sum, SampleCount: &total}
		return nil
	}
	value := m.counter
	target.Counter = &dto.Counter{Value: &value}
	return nil
}
