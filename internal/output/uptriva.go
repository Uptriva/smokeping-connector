package output

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
)

type UptrivaOutput struct {
	cfg    config.UptrivaOutput
	client *http.Client
}

func NewUptrivaOutput(cfg config.UptrivaOutput) *UptrivaOutput {
	return &UptrivaOutput{cfg: cfg, client: &http.Client{Timeout: 20 * time.Second}}
}

func (o *UptrivaOutput) Name() string { return "uptriva" }

type uptrivaSample struct {
	Target   string  `json:"target"`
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
	if res.StatusCode >= 300 {
		return fmt.Errorf("uptriva ingest returned %d", res.StatusCode)
	}
	return nil
}
