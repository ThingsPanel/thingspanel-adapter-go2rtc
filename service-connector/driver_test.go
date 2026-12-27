package main

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscoverCollectReadOnlyStreams(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/streams" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL)
		}
		if u, p, ok := r.BasicAuth(); !ok || u != "reader" || p != "secret" {
			t.Fatal("authorized read-only credentials missing")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"cam-a":{"producers":[{"url":"redacted"}],"consumers":[]},"cam-b":{"producers":[],"consumers":[{}]},"cam-a-sd":{"producers":[],"consumers":[]}}`))
	}))
	defer srv.Close()
	old := newDriverTransport
	newDriverTransport = func() *http.Transport { return &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} }
	defer func() { newDriverTransport = old }()
	cfg := map[string]any{"base_url": srv.URL, "username": "reader", "password": "secret"}
	got, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "cam-a" || got[1].ID != "cam-b" {
		t.Fatalf("unexpected discovered devices: %#v", got)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if readings["cam-a"]["active"] != 1 || readings["cam-a"]["producer_count"] != 1 || readings["cam-b"]["active"] != 0 || readings["cam-b"]["consumer_count"] != 1 {
		t.Fatalf("unexpected readings: %#v", readings)
	}
}

func TestRejectsInsecureAndMalformedEndpoints(t *testing.T) {
	for _, endpoint := range []string{"http://example.test", "https://u:p@example.test", "https://example.test/path", "not a URL"} {
		_, err := Discover(context.Background(), map[string]any{"base_url": endpoint})
		if err == nil {
			t.Errorf("accepted unsafe or malformed endpoint %q", endpoint)
		}
	}
}

func TestRejectsInvalidResponsesAndHTTPStatus(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{{"bad-json", "not json", 200}, {"null", "null", 200}, {"unauthorized", `{"error":"denied"}`, 401}} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			old := newDriverTransport
			newDriverTransport = func() *http.Transport { return &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} }
			defer func() { newDriverTransport = old }()
			_, err := Collect(context.Background(), map[string]any{"base_url": srv.URL})
			if err == nil {
				t.Fatal("invalid response was accepted")
			}
			if strings.Contains(err.Error(), tc.body) {
				t.Fatal("response body leaked into error")
			}
		})
	}
}

func TestTpsimAllowsOnlyExplicitHTTPBuild(t *testing.T) {
	if allowInsecureTestEndpoint() {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/streams" {
				t.Fatalf("unexpected path %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"camera01":{"producers":[{}],"consumers":[]}}`))
		}))
		defer srv.Close()
		got, err := Discover(context.Background(), map[string]any{"base_url": srv.URL})
		if err != nil || len(got) != 1 || got[0].ID != "camera01" {
			t.Fatalf("tpsim HTTP discovery failed: %#v, %v", got, err)
		}
		return
	}
	_, err := Discover(context.Background(), map[string]any{"base_url": "http://sim-go2rtc:1984"})
	if err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("normal build should reject HTTP, got %v", err)
	}
}
