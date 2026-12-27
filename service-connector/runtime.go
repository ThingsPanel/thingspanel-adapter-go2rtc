package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

type handler struct {
	info      sdk.ConnectorInfo
	mu        sync.RWMutex
	bound     map[string]map[string]any // platform device ID -> merged service and device config
	tokens    map[string]string
	clients   map[string]mqtt.Client
	reconcile chan struct{}
}

func newHandler(info sdk.ConnectorInfo) *handler {
	return &handler{info: info, bound: map[string]map[string]any{}, tokens: map[string]string{}, clients: map[string]mqtt.Client{}, reconcile: make(chan struct{}, 1)}
}

func (h *handler) FormConfigFor(ctx context.Context, req sdk.FormConfigRequest) (sdk.FormConfig, error) {
	if req.FormType == "CFG" {
		return sdk.FormConfig{Schema: map[string]any{
			"type": "object", "title": "设备配置", "properties": map[string]any{},
		}}, nil
	}
	return h.FormConfig(ctx)
}

func (h *handler) RawFormDataFor(_ context.Context, req sdk.FormConfigRequest) (any, bool, error) {
	if req.FormType == "VCRT" {
		return map[string]any{}, true, nil
	}
	return nil, false, nil
}

func (h *handler) ListDevices(ctx context.Context, req sdk.DeviceListRequest) (sdk.DeviceListResponse, error) {
	var cfg map[string]any
	if err := json.Unmarshal([]byte(req.Voucher), &cfg); err != nil {
		return sdk.DeviceListResponse{}, fmt.Errorf("invalid access-point voucher: %w", err)
	}
	cfg, err := driverConfig(cfg)
	if err != nil {
		return sdk.DeviceListResponse{}, err
	}
	items, err := Discover(ctx, cfg)
	if err != nil {
		return sdk.DeviceListResponse{}, err
	}
	list := make([]sdk.DiscoveredDevice, 0, len(items))
	seen := map[string]bool{}
	for _, d := range items {
		if d.ID == "" || seen[d.ID] {
			return sdk.DeviceListResponse{}, fmt.Errorf("empty or duplicate remote id")
		}
		seen[d.ID] = true
		list = append(list, sdk.DiscoveredDevice{DeviceName: d.Name, DeviceNumber: deviceNumber(value(cfg, "source_id"), d.ID), Description: d.Description, ProtocolConfig: marshal(map[string]any{"remote_id": d.ID})})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].DeviceNumber < list[j].DeviceNumber })
	page, size := req.Page, req.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 10
	}
	if page-1 > len(list)/size {
		return sdk.DeviceListResponse{Total: len(list), List: []sdk.DiscoveredDevice{}}, nil
	}
	start := (page - 1) * size
	end := start + min(size, len(list)-start)
	return sdk.DeviceListResponse{Total: len(list), List: list[start:end]}, nil
}

func (h *handler) OnDeviceAdd(_ context.Context, req sdk.DeviceAddRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tokens[req.DeviceID] != req.AccessToken || !sameConfig(h.bound[req.DeviceID], req.DeviceConfig) {
		if client := h.clients[req.DeviceID]; client != nil {
			client.Disconnect(250)
		}
		delete(h.clients, req.DeviceID)
	}
	h.bound[req.DeviceID] = clone(req.DeviceConfig)
	h.tokens[req.DeviceID] = req.AccessToken
	return nil
}
func (h *handler) OnConfigUpdate(_ context.Context, req sdk.ConfigUpdateRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.bound[req.DeviceID] = clone(req.DeviceConfig)
	return nil
}
func (h *handler) OnDeviceDelete(_ context.Context, req sdk.DeviceDeleteRequest) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.bound, req.DeviceID)
	delete(h.tokens, req.DeviceID)
	if c := h.clients[req.DeviceID]; c != nil {
		c.Disconnect(250)
	}
	delete(h.clients, req.DeviceID)
	return nil
}
func (h *handler) OnEvent(context.Context, sdk.EventNotification) error {
	select {
	case h.reconcile <- struct{}{}:
	default:
	}
	return nil
}

func value(m map[string]any, k string) string {
	if m == nil {
		return ""
	}
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}
func marshal(v any) string { b, _ := json.Marshal(v); return string(b) }
func clone(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
func deviceNumber(source, id string) string {
	digest := sha256.Sum256([]byte(marshal([]string{"go2rtc", source, id})))
	return fmt.Sprintf("tp-%x", digest[:14])
}

type Device struct{ ID, Name, Description string }

func (h *handler) FormConfig(context.Context) (sdk.FormConfig, error) {
	s := Schema()
	for k, raw := range s["properties"].(map[string]any) {
		p, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		lower := strings.ToLower(k)
		if p["format"] == "password" || strings.Contains(lower, "password") || strings.HasSuffix(lower, "token") || strings.HasSuffix(lower, "api_key") {
			p["inputType"] = "password"
		}
	}
	s["properties"].(map[string]any)["source_id"] = map[string]any{"type": "string", "title": "接入点唯一编号（不同来源请填不同值，绑定后保持固定）"}
	return sdk.FormConfig{Schema: s}, nil
}
func (h *handler) snapshot() (map[string]map[string]any, map[string]string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	cfg := map[string]map[string]any{}
	tok := map[string]string{}
	for id, c := range h.bound {
		cfg[id] = clone(c)
		tok[id] = h.tokens[id]
	}
	return cfg, tok
}

func (h *handler) runTelemetry(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			h.mu.Lock()
			for _, c := range h.clients {
				c.Disconnect(250)
			}
			h.mu.Unlock()
			return
		case <-ticker.C:
			h.publishTelemetry(ctx)
		}
	}
}

func (h *handler) publishTelemetry(ctx context.Context) {
	if h.info.MQTTBroker == "" {
		return
	}
	configs, tokens := h.snapshot()
	groups, sources := groupSources(configs)
	for key, ids := range groups {
		if ctx.Err() != nil {
			return
		}
		call, cancel := context.WithTimeout(ctx, 15*time.Second)
		cfg, err := driverConfig(sources[key])
		if err != nil {
			cancel()
			continue
		}
		readings, err := Collect(call, cfg)
		cancel()
		if err != nil {
			slog.Warn("collection failed", "driver", "go2rtc", "count", len(ids))
			continue
		}
		for _, deviceID := range ids {
			data := readings[value(configs[deviceID], "remote_id")]
			if len(data) == 0 {
				continue
			}
			h.mu.RLock()
			valid := sameConfig(h.bound[deviceID], configs[deviceID])
			h.mu.RUnlock()
			if !valid {
				continue
			}
			m := h.mqttClient(deviceID, tokens[deviceID])
			if m == nil {
				continue
			}
			payload, err := json.Marshal(data)
			if err != nil {
				continue
			}
			t := m.Publish("devices/telemetry", 0, false, payload)
			if !t.WaitTimeout(5*time.Second) || t.Error() != nil {
				continue
			}
			st := m.Publish("devices/status/"+deviceID, 0, false, []byte("1"))
			st.WaitTimeout(5 * time.Second)
		}
	}

}
func (h *handler) mqttClient(deviceID, token string) mqtt.Client {
	h.mu.Lock()
	defer h.mu.Unlock()
	if token == "" || h.tokens[deviceID] != token {
		return nil
	}
	if client := h.clients[deviceID]; client != nil {
		if client.IsConnected() {
			return client
		}
		client.Disconnect(250)
		delete(h.clients, deviceID)
	}
	opts := mqtt.NewClientOptions().AddBroker(h.info.MQTTBroker).SetClientID("go2rtc-" + deviceID).SetUsername(token).SetConnectTimeout(5 * time.Second).SetAutoReconnect(false)
	if pass, ok := h.bound[deviceID]["_tp_password"].(string); ok && pass != "" {
		opts.SetPassword(pass)
	}
	c := mqtt.NewClient(opts)
	t := c.Connect()
	if !t.WaitTimeout(6*time.Second) || t.Error() != nil {
		return nil
	}
	h.clients[deviceID] = c
	return c
}

func groupSources(configs map[string]map[string]any) (map[string][]string, map[string]map[string]any) {
	groups := map[string][]string{}
	sources := map[string]map[string]any{}
	for id, cfg := range configs {
		source := clone(cfg)
		delete(source, "device_number")
		delete(source, "remote_id")
		delete(source, "_tp_password")
		key := marshal(source)
		delete(source, "_tp_scope")
		groups[key] = append(groups[key], id)
		sources[key] = source
	}
	return groups, sources
}
