package source

import (
	"strings"
	"testing"
)

func TestParseRawlogLineValid(t *testing.T) {
	line := "1700000000 example.com 0% 12.5 11.0 12.0 13.0"
	s, ok := parseRawlogLine(line, "home")
	if !ok {
		t.Fatal("expected ok")
	}
	if s.Target != "example.com" {
		t.Errorf("target = %q", s.Target)
	}
	if s.Metrics.LossPct != 0 {
		t.Errorf("loss = %v", s.Metrics.LossPct)
	}
	if s.Metrics.MedianMs != 12.5 {
		t.Errorf("median = %v", s.Metrics.MedianMs)
	}
	if len(s.Metrics.PingsMs) != 3 {
		t.Errorf("pings = %v", s.Metrics.PingsMs)
	}
	if s.Timestamp.Unix() != 1700000000 {
		t.Errorf("ts = %v", s.Timestamp.Unix())
	}
}

func TestParseRawlogLineMalformed(t *testing.T) {
	cases := []string{
		"",
		"abc example.com 0% 12.5",
		"1700000000 example.com xx% 12.5",
		"1700000000 example.com 0% zz",
		"1700000000",
	}
	for _, c := range cases {
		if _, ok := parseRawlogLine(c, "home"); ok {
			t.Errorf("expected failure for %q", c)
		}
	}
}

func TestParseRawlogLinePingsCapped(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("1700000000 example.com 0% 12.5")
	for i := 0; i < 2000; i++ {
		sb.WriteString(" 1.0")
	}
	s, ok := parseRawlogLine(sb.String(), "home")
	if !ok {
		t.Fatal("expected ok")
	}
	if len(s.Metrics.PingsMs) != 1000 {
		t.Errorf("pings len = %d, want cap 1000", len(s.Metrics.PingsMs))
	}
}

func TestParseRawlogLinePartialPings(t *testing.T) {
	line := "1700000000 example.com 50% 12.5 11.0 junk 13.0"
	s, ok := parseRawlogLine(line, "home")
	if !ok {
		t.Fatal("expected ok")
	}
	if len(s.Metrics.PingsMs) != 1 {
		t.Errorf("pings = %v, want only valid prefix", s.Metrics.PingsMs)
	}
}
