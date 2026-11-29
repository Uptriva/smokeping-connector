package source

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
)

func startTestServer(t *testing.T, cfg config.InfluxDBSource) (string, chan model.Sample, context.CancelFunc) {
	t.Helper()
	out := make(chan model.Sample, 64)
	ctx, cancel := context.WithCancel(context.Background())
	ln := listenFree(t)
	cfg.Listen = ln
	src := NewInfluxDBSource(cfg)
	if err := src.Start(ctx, out); err != nil {
		t.Fatalf("start: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		res, err := http.Get("http://" + ln + "/ping")
		if err == nil {
			res.Body.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return "http://" + ln, out, cancel
}

func listenFree(t *testing.T) string {
	t.Helper()
	l, err := netListen()
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := l.Addr().String()
	l.Close()
	return addr
}

func post(t *testing.T, url, token, body string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return res.StatusCode
}

func TestInfluxAuthRejectsWrongToken(t *testing.T) {
	base, _, cancel := startTestServer(t, config.InfluxDBSource{Database: "smokeping", Token: "secret-token"})
	defer cancel()
	code := post(t, base+"/write?db=smokeping", "wrong", "smokeping,host=a loss=0")
	if code != http.StatusUnauthorized {
		t.Errorf("wrong token status = %d", code)
	}
}

func TestInfluxAuthRejectsMissingToken(t *testing.T) {
	base, _, cancel := startTestServer(t, config.InfluxDBSource{Database: "smokeping", Token: "secret-token"})
	defer cancel()
	code := post(t, base+"/write?db=smokeping", "", "smokeping,host=a loss=0")
	if code != http.StatusUnauthorized {
		t.Errorf("missing token status = %d", code)
	}
}

func TestInfluxAuthAcceptsHeaderToken(t *testing.T) {
	base, out, cancel := startTestServer(t, config.InfluxDBSource{Database: "smokeping", Token: "secret-token", Source: "test"})
	defer cancel()
	code := post(t, base+"/write?db=smokeping", "secret-token", "smokeping,host=a loss=1.5,median=0.01 1700000000000000000")
	if code != http.StatusNoContent {
		t.Fatalf("valid token status = %d", code)
	}
	select {
	case s := <-out:
		if s.Target != "a" {
			t.Errorf("target = %q", s.Target)
		}
	case <-time.After(2 * time.Second):
		t.Error("no sample received")
	}
}

func TestInfluxAuthAcceptsQueryToken(t *testing.T) {
	base, _, cancel := startTestServer(t, config.InfluxDBSource{Database: "smokeping", Token: "secret-token", Source: "test"})
	defer cancel()
	code := post(t, base+"/write?db=smokeping&p=secret-token", "", "smokeping,host=a loss=0")
	if code != http.StatusNoContent {
		t.Errorf("query token status = %d", code)
	}
}

func TestInfluxRejectsWrongDatabase(t *testing.T) {
	base, _, cancel := startTestServer(t, config.InfluxDBSource{Database: "smokeping", Token: "secret-token"})
	defer cancel()
	code := post(t, base+"/write?db=other", "secret-token", "smokeping,host=a loss=0")
	if code != http.StatusNotFound {
		t.Errorf("wrong db status = %d", code)
	}
}

func TestInfluxOversizedBodyBounded(t *testing.T) {
	base, _, cancel := startTestServer(t, config.InfluxDBSource{Database: "smokeping", Token: "tok"})
	defer cancel()
	big := bytes.Repeat([]byte("smokeping,host=a loss=0\n"), 200000)
	req, err := http.NewRequest(http.MethodPost, base+"/write?db=smokeping&p=tok", bytes.NewReader(big))
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", res.StatusCode)
	}
}

func TestInfluxMalformedLinesDropped(t *testing.T) {
	base, out, cancel := startTestServer(t, config.InfluxDBSource{Database: "smokeping", Token: "tok", Source: "test"})
	defer cancel()
	body := "garbage\n\n!!!!\nsmokeping,host=good loss=0 1700000000000000000\nmore junk here"
	code := post(t, base+"/write?db=smokeping&p=tok", "", body)
	if code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
	select {
	case s := <-out:
		if s.Target != "good" {
			t.Errorf("target = %q", s.Target)
		}
	case <-time.After(2 * time.Second):
		t.Error("valid sample not extracted from junk")
	}
}
