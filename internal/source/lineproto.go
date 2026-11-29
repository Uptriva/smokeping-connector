package source

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/uptriva/smokeping-connector/internal/model"
)

func splitEscaped(s string, sep byte) []string {
	var parts []string
	var cur strings.Builder
	esc := false
	quoted := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if esc {
			cur.WriteByte(c)
			esc = false
			continue
		}
		if c == '\\' {
			if quoted {
				cur.WriteByte(c)
			}
			esc = true
			continue
		}
		if c == '"' {
			quoted = !quoted
			cur.WriteByte(c)
			continue
		}
		if c == sep && !quoted {
			parts = append(parts, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	parts = append(parts, cur.String())
	return parts
}

func parseFieldValue(v string) (interface{}, bool) {
	if len(v) == 0 {
		return nil, false
	}
	if v[0] == '"' {
		if len(v) >= 2 && v[len(v)-1] == '"' {
			return v[1 : len(v)-1], true
		}
		return nil, false
	}
	if v == "true" || v == "t" || v == "T" || v == "TRUE" || v == "True" {
		return true, true
	}
	if v == "false" || v == "f" || v == "F" || v == "FALSE" || v == "False" {
		return false, true
	}
	if n, err := strconv.ParseFloat(v, 64); err == nil {
		return n, true
	}
	if len(v) > 1 && (v[len(v)-1] == 'i' || v[len(v)-1] == 'u') {
		if n, err := strconv.ParseFloat(v[:len(v)-1], 64); err == nil {
			return n, true
		}
	}
	return nil, false
}

func parseLineProtocol(line string, precision time.Duration, source string) (*model.Sample, error) {
	sections := splitEscaped(line, ' ')
	var parts []string
	for _, s := range sections {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) < 2 {
		return nil, fmt.Errorf("malformed line")
	}

	mt := splitEscaped(parts[0], ',')
	measurement := mt[0]
	tags := map[string]string{}
	for _, t := range mt[1:] {
		kv := splitEscaped(t, '=')
		if len(kv) == 2 {
			tags[kv[0]] = kv[1]
		}
	}

	fields := map[string]interface{}{}
	for _, f := range splitEscaped(parts[1], ',') {
		kv := splitEscaped(f, '=')
		if len(kv) != 2 {
			continue
		}
		if v, ok := parseFieldValue(kv[1]); ok {
			fields[kv[0]] = v
		}
	}

	ts := time.Now().UTC()
	if len(parts) >= 3 {
		if n, err := strconv.ParseInt(parts[2], 10, 64); err == nil {
			ns := precision.Nanoseconds()
			if n <= math.MaxInt64/ns && n >= math.MinInt64/ns {
				ts = time.Unix(0, n*ns).UTC()
			}
		}
	}

	target := tags["host"]
	if target == "" {
		target = tags["target"]
	}
	if target == "" {
		return nil, fmt.Errorf("no host tag")
	}

	s := &model.Sample{
		Timestamp: ts,
		Probe:     tags["probe"],
		Source:    source,
		Target:    target,
	}
	if s.Probe == "" {
		s.Probe = measurement
	}
	if v := tags["slave"]; v != "" {
		s.Source = v
	}

	num := func(k string) (float64, bool) {
		f, ok := fields[k].(float64)
		return f, ok
	}
	ms := func(k string) (float64, bool) {
		f, ok := num(k)
		return f * 1000, ok
	}
	if v, ok := num("loss"); ok {
		s.Metrics.LossPct = v
	}
	if v, ok := num("loss_percent"); ok {
		s.Metrics.LossPct = v
	}
	if v, ok := ms("median"); ok {
		s.Metrics.MedianMs = v
	}
	if v, ok := ms("min"); ok {
		s.Metrics.MinMs = &v
	}
	if v, ok := ms("max"); ok {
		s.Metrics.MaxMs = &v
	}
	if v, ok := num("uptime"); ok {
		s.Metrics.UptimePct = &v
	}
	var pings []float64
	for i := 1; i <= 100; i++ {
		v, ok := ms(fmt.Sprintf("ping%d", i))
		if !ok {
			break
		}
		pings = append(pings, v)
	}
	s.Metrics.PingsMs = pings
	if len(pings) > 0 {
		mn, mx := pings[0], pings[0]
		for _, p := range pings {
			if p < mn {
				mn = p
			}
			if p > mx {
				mx = p
			}
		}
		if s.Metrics.MinMs == nil {
			s.Metrics.MinMs = &mn
		}
		if s.Metrics.MaxMs == nil {
			s.Metrics.MaxMs = &mx
		}
	}
	return s, nil
}
