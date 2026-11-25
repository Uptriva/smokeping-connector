package model

import "time"

type Metrics struct {
	LossPct   float64   `json:"loss_pct"`
	MedianMs  float64   `json:"median_ms"`
	MinMs     *float64  `json:"min_ms,omitempty"`
	MaxMs     *float64  `json:"max_ms,omitempty"`
	PingsMs   []float64 `json:"pings_ms,omitempty"`
	UptimePct *float64  `json:"uptime_pct,omitempty"`
}

type Sample struct {
	Timestamp time.Time `json:"timestamp"`
	Probe     string    `json:"probe"`
	Source    string    `json:"source"`
	Target    string    `json:"target"`
	Metrics   Metrics   `json:"metrics"`
}
