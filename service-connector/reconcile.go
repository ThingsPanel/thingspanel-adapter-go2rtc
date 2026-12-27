package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func startReconciliation(ctx context.Context, platform *sdk.PlatformClient, h *handler) {
	if h.info.BackendURL == "" {
		slog.Warn("binding reconciliation disabled: THINGSPANEL_BACKEND_URL is empty")
		return
	}
	interval := 60 * time.Second
	if raw := strings.TrimSpace(getenv("SERVICE_SYNC_INTERVAL")); raw != "" {
		if d, e := time.ParseDuration(raw); e == nil && d >= 5*time.Second {
			interval = d
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := reconcileOnce(ctx, platform, h); err != nil {
			if sdk.IsAuthFailure(err) {
				current, _ := h.snapshot()
				for id := range current {
					_ = h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: id})
				}
				slog.Error("reconciliation stopped: managed runtime identity rejected", "error", err)
				return
			}
			slog.Warn("binding reconciliation failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-h.reconcile:
		}
	}
}

func reconcileOnce(ctx context.Context, platform *sdk.PlatformClient, h *handler) error {
	raw, err := platform.ServiceAccessList(ctx)
	if err != nil {
		return err
	}
	var accesses []map[string]any
	if len(raw) == 0 {
		return fmt.Errorf("missing service access data")
	}
	if string(raw) != "null" {
		if err = json.Unmarshal(raw, &accesses); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	current, tokens := h.snapshot()
	for _, access := range accesses {
		voucher := parseMap(access["voucher"])
		devices, _ := access["devices"].([]any)
		for _, item := range devices {
			dev, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, _ := dev["id"].(string)
			if id == "" {
				continue
			}
			cfg := clone(voucher)
			cfg["_tp_scope"] = marshal([]any{access["tenant_id"], access["id"]})
			cfg["remote_id"] = value(parseMap(dev["protocol_config"]), "remote_id")
			if n, _ := dev["device_number"].(string); n != "" {
				cfg["device_number"] = n
			}
			deviceVoucher := parseMap(dev["voucher"])
			token, _ := deviceVoucher["username"].(string)
			cfg["_tp_password"], _ = deviceVoucher["password"].(string)
			if old, ok := current[id]; !ok || tokens[id] != token || old["_tp_password"] != cfg["_tp_password"] {
				err = h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: id, DeviceConfig: cfg, AccessToken: token})
			} else if !sameConfig(old, cfg) {
				err = h.OnConfigUpdate(ctx, sdk.ConfigUpdateRequest{DeviceID: id, DeviceConfig: cfg})
			} else {
				err = nil
			}
			if err != nil {
				slog.Warn("could not apply binding", "device_id", id, "error", err)
				continue
			}
			seen[id] = true
		}
	}
	for id := range current {
		if !seen[id] {
			_ = h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: id})
		}
	}
	return nil
}

func parseMap(v any) map[string]any {
	out := map[string]any{}
	switch x := v.(type) {
	case string:
		_ = json.Unmarshal([]byte(x), &out)
	case map[string]any:
		for k, v := range x {
			out[k] = v
		}
	}
	return out
}
func sameConfig(a, b map[string]any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
func getenv(k string) string { return strings.TrimSpace(os.Getenv(k)) }
