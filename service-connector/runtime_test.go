package main

import (
	"context"

	"fmt"

	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"

	"strings"
	"testing"
)

func TestBindingLifecycle(t *testing.T) {
	var access = []any{map[string]any{"voucher": `{"source_id":"a"}`, "devices": []any{map[string]any{"id": "dev1", "protocol_config": `{"remote_id":"one","source_id":"wrong"}`, "voucher": `{"username":"unit"}`}}}}
	body := marshal(access)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/plugin/service/access/list" || r.Header.Get("Authorization") != "Bearer local" {
			http.Error(w, "bad auth", 401)
			return
		}
		fmt.Fprintf(w, `{"data":%s}`, body)
	}))
	defer srv.Close()
	info := sdk.ConnectorInfo{ServiceIdentifier: "go2rtc", RuntimeToken: "local", BackendURL: srv.URL, MQTTBroker: ""}
	h := newHandler(info)
	c := sdk.NewPlatformClient(info, nil)
	ctx := context.Background()
	sync := func() {
		if err := reconcileOnce(ctx, c, h); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	b, tok := h.snapshot()
	if b["dev1"]["remote_id"] != "one" || b["dev1"]["source_id"] != "a" || tok["dev1"] != "unit" {
		t.Fatal("bad binding")
	}
	body = strings.ReplaceAll(body, "unit", "rotated")
	sync()
	_, tok = h.snapshot()
	if tok["dev1"] != "rotated" {
		t.Fatal("rotation")
	}
	body = "[]"
	sync()
	b, _ = h.snapshot()
	if len(b) != 0 || len(h.clients) != 0 {
		t.Fatal("unbind")
	}
}
