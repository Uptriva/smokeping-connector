package output

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
)

type UptrivaOutput struct {
	cfg    config.UptrivaOutput
	client *http.Client
}

func NewUptrivaOutput(cfg config.UptrivaOutput) (*UptrivaOutput, error) {
	if u, err := url.Parse(cfg.Endpoint); err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid uptriva endpoint %q", cfg.Endpoint)
	} else if u.Scheme != "https" {
		h := u.Hostname()
		if u.Scheme != "http" || (h != "localhost" && h != "127.0.0.1" && h != "::1") {
			return nil, fmt.Errorf("uptriva endpoint must use https (got %q) — refusing to send the bearer token in plaintext", cfg.Endpoint)
		}
	}
	client := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &UptrivaOutput{cfg: cfg, client: client}, nil
}

func (o *UptrivaOutput) Name() string { return "uptriva" }

type uptrivaSample struct {
	Target   string  `json:"target"`
	Probe    string  `json:"probe"`
	RTTMs    float64 `json:"rtt_ms"`
	LossPct  float64 `json:"loss_pct"`
	Location string  `json:"location"`
	Ts       int64   `json:"ts"`
}

func (o *UptrivaOutput) SendBatch(ctx context.Context, samples []model.Sample) error {
	loc := o.cfg.Location
	out := make([]uptrivaSample, 0, len(samples))
	for _, s := range samples {
		l := s.Source
		if l == "" {
			l = loc
		}
		out = append(out, uptrivaSample{
			Target:   s.Target,
			Probe:    s.Probe,
			RTTMs:    s.Metrics.MedianMs,
			LossPct:  s.Metrics.LossPct,
			Location: l,
			Ts:       s.Timestamp.Unix(),
		})
	}
	payload, err := json.Marshal(map[string]interface{}{"samples": out})
	if err != nil {
		return err
	}
	url := fmt.Sprintf("%s/api/v1/uptime/ingest/network", o.cfg.Endpoint)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.cfg.Token)
	res, err := o.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("uptriva ingest returned %d", res.StatusCode)
	}
	return nil
}
