package source

import (
	"context"
	"crypto/subtle"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
)

type InfluxDBSource struct {
	cfg    config.InfluxDBSource
	server *http.Server
}

func NewInfluxDBSource(cfg config.InfluxDBSource) *InfluxDBSource {
	return &InfluxDBSource{cfg: cfg}
}

func (s *InfluxDBSource) Name() string { return "influxdb" }

func (s *InfluxDBSource) Start(ctx context.Context, out chan<- model.Sample) error {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /write", func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Token != "" {
			q := r.URL.Query()
			want := []byte(s.cfg.Token)
			qp := []byte(q.Get("p"))
			hd := []byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
			qpOK := subtle.ConstantTimeCompare(qp, want) == 1 && len(qp) > 0
			hdOK := subtle.ConstantTimeCompare(hd, want) == 1 && len(hd) > 0
			if !qpOK && !hdOK {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		if s.cfg.Database != "" && r.URL.Query().Get("db") != s.cfg.Database {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		precision := time.Nanosecond
		switch r.URL.Query().Get("precision") {
		case "ms":
			precision = time.Millisecond
		case "s":
			precision = time.Second
		case "u":
			precision = time.Microsecond
		}
		const maxBody = 4 << 20
		if r.ContentLength > maxBody {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(body) > maxBody {
			w.Header().Set("Connection", "close")
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		for _, line := range strings.Split(string(body), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			sample, err := parseLineProtocol(line, precision, s.cfg.Source)
			if err != nil {
				continue
			}
			select {
			case out <- *sample:
			case <-ctx.Done():
				w.WriteHeader(http.StatusNoContent)
				return
			case <-time.After(5 * time.Second):
				log.Printf("influxdb source: pipeline full, dropping sample for %s", sample.Target)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /query", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results":[{"statement_id":0,"series":[{"name":"databases","columns":["name"],"values":[["smokeping"]]}]}]}`))
	})

	listen := s.cfg.Listen
	if listen == "" {
		listen = ":8086"
	}
	s.server = &http.Server{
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
		s.server.Shutdown(shutdownCtx)
	}()
	go func() {
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("influxdb source: %v", err)
		}
	}()
	if s.cfg.Token == "" {
		log.Printf("influxdb source listening on %s (no auth token configured — anyone who can reach this port can inject samples)", listen)
	} else {
		log.Printf("influxdb source listening on %s", listen)
	}
	return nil
}
