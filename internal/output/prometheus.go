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

const maxSeries = 10000

type promEntry struct {
	sample    model.Sample
	updatedAt time.Time
}

type PrometheusOutput struct {
	cfg    config.PrometheusOutput
	mu     sync.RWMutex
	latest map[string]promEntry
	server *http.Server
	warned bool
}

func NewPrometheusOutput(cfg config.PrometheusOutput) *PrometheusOutput {
	return &PrometheusOutput{cfg: cfg, latest: map[string]promEntry{}}
}

func (o *PrometheusOutput) Name() string { return "prometheus" }

func (o *PrometheusOutput) SendBatch(ctx context.Context, samples []model.Sample) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	for k, e := range o.latest {
		if now.Sub(e.updatedAt) > 30*time.Minute {
			delete(o.latest, k)
		}
	}
	for _, s := range samples {
		k := fmt.Sprintf("%s|%s|%s", s.Probe, s.Source, s.Target)
		if _, exists := o.latest[k]; !exists && len(o.latest) >= maxSeries {
			if !o.warned {
				log.Printf("prometheus output: series cap %d reached, dropping new series", maxSeries)
				o.warned = true
			}
			continue
		}
		o.latest[k] = promEntry{sample: s, updatedAt: now}
	}
	return nil
}

func escLabel(v string) string {
	return strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n").Replace(v)
}

func labelSet(s model.Sample) string {
	return fmt.Sprintf("{probe=\"%s\",source=\"%s\",target=\"%s\"}", escLabel(s.Probe), escLabel(s.Source), escLabel(s.Target))
}

func (o *PrometheusOutput) renderMetrics() string {
	o.mu.RLock()
	defer o.mu.RUnlock()
	var b strings.Builder
	b.WriteString("# HELP smokeping_median_ms Median RTT in milliseconds\n# TYPE smokeping_median_ms gauge\n")
	for _, e := range o.latest {
		s := e.sample
		fmt.Fprintf(&b, "smokeping_median_ms%s %g %d\n", labelSet(s), s.Metrics.MedianMs, s.Timestamp.UnixMilli())
	}
	b.WriteString("# HELP smokeping_loss_pct Packet loss percentage\n# TYPE smokeping_loss_pct gauge\n")
	for _, e := range o.latest {
		s := e.sample
		fmt.Fprintf(&b, "smokeping_loss_pct%s %g %d\n", labelSet(s), s.Metrics.LossPct, s.Timestamp.UnixMilli())
	}
	b.WriteString("# HELP smokeping_min_ms Minimum RTT in milliseconds\n# TYPE smokeping_min_ms gauge\n")
	for _, e := range o.latest {
		s := e.sample
		if s.Metrics.MinMs == nil {
			continue
		}
		fmt.Fprintf(&b, "smokeping_min_ms%s %g %d\n", labelSet(s), *s.Metrics.MinMs, s.Timestamp.UnixMilli())
	}
	b.WriteString("# HELP smokeping_max_ms Maximum RTT in milliseconds\n# TYPE smokeping_max_ms gauge\n")
	for _, e := range o.latest {
		s := e.sample
		if s.Metrics.MaxMs == nil {
			continue
		}
		fmt.Fprintf(&b, "smokeping_max_ms%s %g %d\n", labelSet(s), *s.Metrics.MaxMs, s.Timestamp.UnixMilli())
	}
	b.WriteString("# HELP smokeping_jitter_ms RTT spread (max-min) in milliseconds\n# TYPE smokeping_jitter_ms gauge\n")
	for _, e := range o.latest {
		s := e.sample
		if s.Metrics.MinMs == nil || s.Metrics.MaxMs == nil {
			continue
		}
		fmt.Fprintf(&b, "smokeping_jitter_ms%s %g %d\n", labelSet(s), *s.Metrics.MaxMs-*s.Metrics.MinMs, s.Timestamp.UnixMilli())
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
	o.server = &http.Server{
		Addr:              listen,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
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
