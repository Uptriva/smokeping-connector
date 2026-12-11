package config

import (
	"bytes"
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type InfluxDBSource struct {
	Enabled  bool   `yaml:"enabled"`
	Listen   string `yaml:"listen"`
	Database string `yaml:"database"`
	Source   string `yaml:"source"`
	Token    string `yaml:"token"`
}

type RawlogSource struct {
	Enabled bool   `yaml:"enabled"`
	Path    string `yaml:"path"`
	Source  string `yaml:"source"`
}

type Sources struct {
	InfluxDB InfluxDBSource `yaml:"influxdb"`
	Rawlog   RawlogSource   `yaml:"rawlog"`
}

type UptrivaOutput struct {
	Enabled  bool   `yaml:"enabled"`
	Endpoint string `yaml:"endpoint"`
	Token    string `yaml:"token"`
	Location string `yaml:"location"`
}

type WebhookOutput struct {
	Enabled bool              `yaml:"enabled"`
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers"`
}

type PrometheusOutput struct {
	Enabled bool   `yaml:"enabled"`
	Listen  string `yaml:"listen"`
}

type Outputs struct {
	Uptriva    UptrivaOutput    `yaml:"uptriva"`
	Webhook    WebhookOutput    `yaml:"webhook"`
	Prometheus PrometheusOutput `yaml:"prometheus"`
}

type Batch struct {
	Size         int `yaml:"size"`
	FlushSeconds int `yaml:"flush_seconds"`
}

type Config struct {
	Sources Sources `yaml:"sources"`
	Outputs Outputs `yaml:"outputs"`
	Batch   Batch   `yaml:"batch"`
}

func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	if err := decoder.Decode(&c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if c.Batch.Size <= 0 {
		c.Batch.Size = 200
	}
	if c.Batch.FlushSeconds <= 0 {
		c.Batch.FlushSeconds = 10
	}
	c.Sources.InfluxDB.Token = os.ExpandEnv(c.Sources.InfluxDB.Token)
	c.Outputs.Uptriva.Token = os.ExpandEnv(c.Outputs.Uptriva.Token)
	for k, v := range c.Outputs.Webhook.Headers {
		c.Outputs.Webhook.Headers[k] = os.ExpandEnv(v)
	}
	return &c, nil
}

func (c *Config) FlushInterval() time.Duration {
	return time.Duration(c.Batch.FlushSeconds) * time.Second
}
