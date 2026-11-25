package output

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
)

type PrometheusOutput struct {
	cfg     config.PrometheusOutput
	mu      sync.RWMutex
	latest  map[string]model.Sample
	server  *http.Server
}

func NewPrometheusOutput(cfg config.PrometheusOutput) *PrometheusOutput {
	return &PrometheusOutput{cfg: cfg, latest: map[string]model.Sample{}}
}

func (o *PrometheusOutput) Name() string { return "prometheus" }

func (o *PrometheusOutput) SendBatch(ctx context.Context, samples []model.Sample) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, s := range samples {
		o.latest[fmt.Sprintf("%s|%s|%s", s.Probe, s.Source, s.Target)] = s
	}
	return nil
}

func escLabel(v string) string {
	return strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n").Replace(v)
}

func (o *PrometheusOutput) renderMetrics() string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	var b strings.Builder
	b.WriteString("# HELP smokeping_median_ms Median RTT in milliseconds\n# TYPE smokeping_median_ms gauge\n")
	for _, s := range o.latest {
		l := fmt.Sprintf("{probe=%q,source=%q,target=%q}", escLabel(s.Probe), escLabel(s.Source), escLabel(s.Target))
		fmt.Fprintf(&b, "smokeping_median_ms%s %g %d\n", l, s.Metrics.MedianMs, s.Timestamp.UnixMilli())
	}
	b.WriteString("# HELP smokeping_loss_pct Packet loss percentage\n# TYPE smokeping_loss_pct gauge\n")
	for _, s := range o.latest {
		l := fmt.Sprintf("{probe=%q,source=%q,target=%q}", escLabel(s.Probe), escLabel(s.Source), escLabel(s.Target))
		fmt.Fprintf(&b, "smokeping_loss_pct%s %g %d\n", l, s.Metrics.LossPct, s.Timestamp.UnixMilli())
	}
	b.WriteString("# HELP smokeping_min_ms Minimum RTT in milliseconds\n# TYPE smokeping_min_ms gauge\n")
	for _, s := range o.latest {
		if s.Metrics.MinMs == nil {
			continue
		}
		l := fmt.Sprintf("{probe=%q,source=%q,target=%q}", escLabel(s.Probe), escLabel(s.Source), escLabel(s.Target))
		fmt.Fprintf(&b, "smokeping_min_ms%s %g %d\n", l, *s.Metrics.MinMs, s.Timestamp.UnixMilli())
	}
	b.WriteString("# HELP smokeping_max_ms Maximum RTT in milliseconds\n# TYPE smokeping_max_ms gauge\n")
	for _, s := range o.latest {
		if s.Metrics.MaxMs == nil {
			continue
		}
		l := fmt.Sprintf("{probe=%q,source=%q,target=%q}", escLabel(s.Probe), escLabel(s.Source), escLabel(s.Target))
		fmt.Fprintf(&b, "smokeping_max_ms%s %g %d\n", l, *s.Metrics.MaxMs, s.Timestamp.UnixMilli())
	}
	b.WriteString("# HELP smokeping_jitter_ms RTT spread (max-min) in milliseconds\n# TYPE smokeping_jitter_ms gauge\n")
	for _, s := range o.latest {
		if s.Metrics.MinMs == nil || s.Metrics.MaxMs == nil {
			continue
		}
		l := fmt.Sprintf("{probe=%q,source=%q,target=%q}", escLabel(s.Probe), escLabel(s.Source), escLabel(s.Target))
		fmt.Fprintf(&b, "smokeping_jitter_ms%s %g %d\n", l, *s.Metrics.MaxMs-*s.Metrics.MinMs, s.Timestamp.UnixMilli())
	}
	return b.String()
}

func (o *PrometheusOutput) Start(ctx context.Context) {
	listen := o.cfg.Listen
	if listen == "" {
		listen = ":9100"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(o.renderMetrics()))
	})
	o.server = &http.Server{Addr: listen, Handler: mux}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		o.server.Shutdown(shutdownCtx)
	}()
	go func() {
		if err := o.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("prometheus output: %v", err)
		}
	}()
	log.Printf("prometheus output listening on %s", listen)
}
