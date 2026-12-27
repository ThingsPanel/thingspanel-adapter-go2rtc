package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// The legacy UI may serialize input controls as strings, including arrays and numeric values.
func driverConfig(raw map[string]any) (map[string]any, error) {
	cfg := clone(raw)
	props, _ := Schema()["properties"].(map[string]any)
	for k, v := range props {
		p, _ := v.(map[string]any)
		s, ok := cfg[k].(string)
		if !ok {
			continue
		}
		t := strings.TrimSpace(s)
		switch p["type"] {
		case "integer", "number":
			if t == "" {
				delete(cfg, k)
				continue
			}
			var n float64
			if json.Unmarshal([]byte(t), &n) == nil && t != "null" {
				cfg[k] = n
			}
		case "boolean":
			if b, e := strconv.ParseBool(t); e == nil {
				cfg[k] = b
			}
		case "array", "object":
			if t == "" {
				delete(cfg, k)
				continue
			}
			if strings.HasPrefix(t, "[") || strings.HasPrefix(t, "{") {
				var decoded any
				if json.Unmarshal([]byte(t), &decoded) != nil {
					return nil, fmt.Errorf("invalid JSON field %s", k)
				}
				cfg[k] = decoded
			}
		}
	}
	return cfg, nil
}
