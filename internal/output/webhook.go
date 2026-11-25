package output

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
)

type WebhookOutput struct {
	cfg    config.WebhookOutput
	client *http.Client
}

func NewWebhookOutput(cfg config.WebhookOutput) *WebhookOutput {
	return &WebhookOutput{cfg: cfg, client: &http.Client{Timeout: 15 * time.Second}}
}

func (o *WebhookOutput) Name() string { return "webhook" }

func (o *WebhookOutput) SendBatch(ctx context.Context, samples []model.Sample) error {
	payload, err := json.Marshal(map[string]interface{}{"source": "smokeping", "samples": samples})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.cfg.URL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range o.cfg.Headers {
		req.Header.Set(k, v)
	}
	res, err := o.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("webhook returned %d", res.StatusCode)
	}
	return nil
}
