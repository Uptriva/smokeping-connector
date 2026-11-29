package output

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
)

func TestWebhookDoesNotFollowRedirects(t *testing.T) {
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil.example.com/collect", http.StatusFound)
	}))
	defer redirector.Close()

	o := NewWebhookOutput(config.WebhookOutput{URL: redirector.URL})
	err := o.SendBatch(context.Background(), []model.Sample{{Target: "x"}})
	if err == nil {
		t.Fatal("expected error: redirect must not be followed")
	}
}

func TestWebhookSendsCustomHeaders(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("X-Api-Key")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	o := NewWebhookOutput(config.WebhookOutput{URL: srv.URL, Headers: map[string]string{"X-Api-Key": "secret"}})
	if err := o.SendBatch(context.Background(), []model.Sample{{Target: "x"}}); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "secret" {
		t.Errorf("header = %q", gotAuth)
	}
}

func TestUptrivaRejectsPlaintextEndpoint(t *testing.T) {
	_, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "http://api.example.com", Token: "sk_x"})
	if err == nil {
		t.Fatal("expected plaintext endpoint rejection")
	}
}

func TestUptrivaAllowsLocalhostHttp(t *testing.T) {
	if _, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "http://localhost:8080", Token: "sk_x"}); err != nil {
		t.Errorf("localhost http should be allowed: %v", err)
	}
	if _, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "http://127.0.0.1:8080", Token: "sk_x"}); err != nil {
		t.Errorf("127.0.0.1 http should be allowed: %v", err)
	}
}

func TestUptrivaAllowsHttps(t *testing.T) {
	if _, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: "https://api.uptriva.com", Token: "sk_x"}); err != nil {
		t.Errorf("https should be allowed: %v", err)
	}
}

func TestUptrivaRejectsInvalidEndpoint(t *testing.T) {
	for _, ep := range []string{"", "not-a-url", "ftp://x.com"} {
		if _, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: ep, Token: "sk_x"}); err == nil {
			t.Errorf("expected rejection for %q", ep)
		}
	}
}

func TestUptrivaDoesNotFollowRedirects(t *testing.T) {
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil.example.com/collect", http.StatusFound)
	}))
	defer redirector.Close()

	o, err := NewUptrivaOutput(config.UptrivaOutput{Endpoint: redirector.URL, Token: "sk_x"})
	if err != nil {
		t.Fatal(err)
	}
	if err := o.SendBatch(context.Background(), []model.Sample{{Target: "x"}}); err == nil {
		t.Fatal("expected error: redirect must not be followed")
	}
}
