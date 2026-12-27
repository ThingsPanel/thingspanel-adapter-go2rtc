package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const maxResponseBytes = 2 << 20

var newDriverTransport = func() *http.Transport {
	return &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
}

func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"base_url", "source_id"}, "properties": map[string]any{
		"base_url":   map[string]any{"type": "string", "title": "go2rtc 地址", "description": "只读读取 /api/streams；生产环境必须使用 HTTPS。"},
		"source_id":  map[string]any{"type": "string", "title": "接入点唯一编号"},
		"username":   map[string]any{"type": "string", "title": "go2rtc 用户名"},
		"password":   map[string]any{"type": "string", "title": "go2rtc 密码", "format": "password"},
		"timeout_ms": map[string]any{"type": "integer", "title": "请求超时（毫秒）", "default": 3000, "minimum": 100, "maximum": 10000},
	}}
}

type streamState struct {
	Producers []json.RawMessage `json:"producers"`
	Consumers []json.RawMessage `json:"consumers"`
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	streams, err := readStreams(ctx, cfg)
	if err != nil {
		return nil, err
	}
	items := make([]Device, 0, len(streams))
	for name := range streams {
		if name == "" || strings.HasSuffix(name, "-sd") || strings.HasSuffix(name, "-lens1") || strings.HasSuffix(name, "-lens2") {
			continue
		}
		items = append(items, Device{ID: name, Name: "米家摄像头 " + name, Description: "go2rtc 已登记的视频流（只读状态）"})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	streams, err := readStreams(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any)
	for name, s := range streams {
		if name == "" || strings.HasSuffix(name, "-sd") || strings.HasSuffix(name, "-lens1") || strings.HasSuffix(name, "-lens2") {
			continue
		}
		active := 0
		if len(s.Producers) > 0 {
			active = 1
		}
		out[name] = map[string]any{"active": active, "producer_count": len(s.Producers), "consumer_count": len(s.Consumers)}
	}
	return out, nil
}

func readStreams(ctx context.Context, cfg map[string]any) (map[string]streamState, error) {
	base := strings.TrimRight(value(cfg, "base_url"), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && allowInsecureTestEndpoint())) {
		return nil, errors.New("base_url must be a valid HTTPS URL (HTTP is only available in tpsim builds)")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("base_url must not contain credentials, query, or fragment")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, errors.New("base_url must be an origin without a path")
	}
	base = u.Scheme + "://" + u.Host
	timeout := 3 * time.Second
	if n, ok := cfg["timeout_ms"].(float64); ok && n >= 100 && n <= 10000 {
		timeout = time.Duration(n) * time.Millisecond
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, base+"/api/streams", nil)
	if err != nil {
		return nil, errors.New("cannot build go2rtc request")
	}
	if user := value(cfg, "username"); user != "" {
		pass, _ := cfg["password"].(string)
		req.SetBasicAuth(user, pass)
	}
	client := &http.Client{Timeout: timeout, Transport: newDriverTransport(), CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("go2rtc redirects are disabled") }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("go2rtc request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("go2rtc returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, errors.New("could not read go2rtc response")
	}
	if len(body) > maxResponseBytes {
		return nil, errors.New("go2rtc response exceeds 2 MiB")
	}
	var streams map[string]streamState
	if err := json.Unmarshal(body, &streams); err != nil || streams == nil {
		return nil, errors.New("invalid go2rtc streams response")
	}
	return streams, nil
}
