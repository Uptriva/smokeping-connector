package output

import (
	"strings"
	"testing"

	"github.com/uptriva/smokeping-connector/internal/model"
)

func TestEscLabel(t *testing.T) {
	got := escLabel("a\"b\\c\nd")
	if got != `a\"b\\c\nd` {
		t.Errorf("escLabel = %q", got)
	}
}

func TestRenderMetricsLabelInjection(t *testing.T) {
	o := NewPrometheusOutput(testPromCfg())
	s := model.Sample{
		Probe:  "fping",
		Source: "home",
		Target: "evil\"x\ninjected_metric 1",
	}
	s.Metrics.MedianMs = 5
	s.Metrics.LossPct = 0
	if err := o.SendBatch(nil, []model.Sample{s}); err != nil {
		t.Fatal(err)
	}
	out := o.renderMetrics()
	if strings.Contains(out, "injected_metric 1\n") {
		t.Error("label injection not neutralized")
	}
	if !strings.Contains(out, `evil\"x\ninjected_metric 1`) {
		t.Error("escaped target missing")
	}
}

func TestSeriesCap(t *testing.T) {
	o := NewPrometheusOutput(testPromCfg())
	for i := 0; i < maxSeries+50; i++ {
		s := model.Sample{Probe: "p", Source: "s", Target: strings.Repeat("t", 1) + string(rune('a'+i%26)) + string(rune('a'+i/26))}
		s.Metrics.MedianMs = 1
		if err := o.SendBatch(nil, []model.Sample{s}); err != nil {
			t.Fatal(err)
		}
	}
	if len(o.latest) > maxSeries {
		t.Errorf("series len = %d, cap %d", len(o.latest), maxSeries)
	}
}
