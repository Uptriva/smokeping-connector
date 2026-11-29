package source

import (
	"strings"
	"testing"
	"time"
)

func TestParseLineProtocolBasic(t *testing.T) {
	line := `smokeping,host=example.com,probe=fping loss=0,median=0.012,min=0.010,max=0.015 1700000000000000000`
	s, err := parseLineProtocol(line, time.Nanosecond, "testsrc")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s.Target != "example.com" {
		t.Errorf("target = %q", s.Target)
	}
	if s.Probe != "fping" {
		t.Errorf("probe = %q", s.Probe)
	}
	if s.Metrics.LossPct != 0 {
		t.Errorf("loss = %v", s.Metrics.LossPct)
	}
	wantMedian := 12.0
	if s.Metrics.MedianMs < wantMedian-0.001 || s.Metrics.MedianMs > wantMedian+0.001 {
		t.Errorf("median = %v, want ~%v", s.Metrics.MedianMs, wantMedian)
	}
	if s.Timestamp.Unix() != 1700000000 {
		t.Errorf("ts = %v", s.Timestamp.Unix())
	}
}

func TestParseLineProtocolMissingHost(t *testing.T) {
	_, err := parseLineProtocol(`smokeping,probe=x loss=0 1700000000000000000`, time.Nanosecond, "s")
	if err == nil {
		t.Fatal("expected error for missing host tag")
	}
}

func TestParseLineProtocolMalformed(t *testing.T) {
	cases := []string{
		"",
		"   ",
		"onlyonepart",
		",,",
		"smokeping",
	}
	for _, c := range cases {
		if _, err := parseLineProtocol(c, time.Nanosecond, "s"); err == nil {
			t.Errorf("expected error for %q", c)
		}
	}
}

func TestParseLineProtocolQuotedStringWithCommaAndSpace(t *testing.T) {
	line := `smokeping,host=h1 loss=0,median=0.005,note="hello, world peace" 1700000000000000000`
	s, err := parseLineProtocol(line, time.Nanosecond, "s")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s.Target != "h1" {
		t.Errorf("target = %q", s.Target)
	}
	if s.Metrics.MedianMs != 5.0 {
		t.Errorf("median = %v, want 5.0", s.Metrics.MedianMs)
	}
}

func TestParseLineProtocolTimestampOverflow(t *testing.T) {
	line := `smokeping,host=h1 loss=0 99999999999999999999999999`
	s, err := parseLineProtocol(line, time.Nanosecond, "s")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if time.Since(s.Timestamp) > time.Minute {
		t.Errorf("overflow ts should fall back to now, got %v", s.Timestamp)
	}
}

func TestParseLineProtocolPingsSeries(t *testing.T) {
	line := `smokeping,host=h1 ping1=0.001,ping2=0.002,ping3=0.003 1700000000000000000`
	s, err := parseLineProtocol(line, time.Nanosecond, "s")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(s.Metrics.PingsMs) != 3 {
		t.Fatalf("pings len = %d", len(s.Metrics.PingsMs))
	}
	if *s.Metrics.MinMs != 1.0 || *s.Metrics.MaxMs != 3.0 {
		t.Errorf("min/max = %v/%v", *s.Metrics.MinMs, *s.Metrics.MaxMs)
	}
}

func TestParseLineProtocolNegativeAndHugeValues(t *testing.T) {
	line := `smokeping,host=h1 loss=-5,median=-1 1700000000000000000`
	s, err := parseLineProtocol(line, time.Nanosecond, "s")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s.Metrics.LossPct != -5 {
		t.Errorf("loss = %v", s.Metrics.LossPct)
	}
}

func TestSplitEscaped(t *testing.T) {
	got := splitEscaped(`a\ b c`, ' ')
	if len(got) != 2 || got[0] != "a b" || got[1] != "c" {
		t.Errorf("splitEscaped = %v", got)
	}
}

func TestParseLineProtocolLongInput(t *testing.T) {
	long := strings.Repeat("a", 1<<20)
	line := `smokeping,host=` + long + ` loss=0`
	s, err := parseLineProtocol(line, time.Nanosecond, "s")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(s.Target) != 1<<20 {
		t.Errorf("target len = %d", len(s.Target))
	}
}
