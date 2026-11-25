package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
	"github.com/uptriva/smokeping-connector/internal/output"
	"github.com/uptriva/smokeping-connector/internal/pipeline"
	"github.com/uptriva/smokeping-connector/internal/source"
)

type Source interface {
	Name() string
	Start(ctx context.Context, out chan<- model.Sample) error
}

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var outputs []pipeline.Output
	if cfg.Outputs.Uptriva.Enabled {
		if cfg.Outputs.Uptriva.Endpoint == "" || cfg.Outputs.Uptriva.Token == "" {
			log.Fatal("outputs.uptriva requires endpoint and token")
		}
		uptrivaOut, err := output.NewUptrivaOutput(cfg.Outputs.Uptriva)
		if err != nil {
			log.Fatalf("outputs.uptriva: %v", err)
		}
		outputs = append(outputs, uptrivaOut)
		log.Printf("output uptriva -> %s", cfg.Outputs.Uptriva.Endpoint)
	}
	if cfg.Outputs.Webhook.Enabled {
		if cfg.Outputs.Webhook.URL == "" {
			log.Fatal("outputs.webhook requires url")
		}
		outputs = append(outputs, output.NewWebhookOutput(cfg.Outputs.Webhook))
		log.Printf("output webhook -> %s", cfg.Outputs.Webhook.URL)
	}
	var promOut *output.PrometheusOutput
	if cfg.Outputs.Prometheus.Enabled {
		promOut = output.NewPrometheusOutput(cfg.Outputs.Prometheus)
		outputs = append(outputs, promOut)
	}
	if len(outputs) == 0 {
		log.Fatal("no outputs enabled")
	}

	pipe := pipeline.New(cfg.Batch.Size, cfg.FlushInterval(), outputs...)

	var sources []Source
	if cfg.Sources.InfluxDB.Enabled {
		sources = append(sources, source.NewInfluxDBSource(cfg.Sources.InfluxDB))
	}
	if cfg.Sources.Rawlog.Enabled {
		sources = append(sources, source.NewRawlogSource(cfg.Sources.Rawlog))
	}
	if len(sources) == 0 {
		log.Fatal("no sources enabled")
	}
	for _, s := range sources {
		if err := s.Start(ctx, pipe.In()); err != nil {
			log.Fatalf("source %s: %v", s.Name(), err)
		}
	}
	if promOut != nil {
		promOut.Start(ctx)
	}

	log.Printf("smokeping-connector running (%d sources, %d outputs)", len(sources), len(outputs))
	pipe.Run(ctx)
	log.Printf("shutdown complete")
}
