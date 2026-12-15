package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"xxgkami/backend/internal/model"
)

// WebhookService implements the per-API-key webhook configuration of the Java
// version and the open-platform callback contract.
type WebhookService struct{ Core *Core }

type webhookConfig struct {
	URL    string `json:"url"`
	Method string `json:"method"`
	Params []struct {
		Key   string `json:"key"`
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"params"`
}

func (w *WebhookService) Trigger(apiKey *model.ApiKey, card *model.Card, clientIP string) {
	if apiKey == nil || strings.TrimSpace(apiKey.WebhookConfig) == "" {
		return
	}
	var cfg webhookConfig
	if err := json.Unmarshal([]byte(apiKey.WebhookConfig), &cfg); err != nil || cfg.URL == "" {
		return
	}
	if strings.Contains(cfg.URL, "/api/custom/") && strings.Contains(cfg.URL, "/use") {
		return // prevent webhook/custom-interface loop
	}
	variables := map[string]string{
		"time":            time.Now().Format("2006-01-02 15:04:05"),
		"client_ip":       clientIP,
		"card_key":        card.CardKey,
		"api_key":         apiKey.APIKey,
		"remaining_time":  fmt.Sprintf("%d days", card.Duration),
		"remaining_count": fmt.Sprintf("%d", card.RemainingCount),
		"machine_code":    card.MachineCode,
		"card_status":     fmt.Sprintf("%d", card.Status),
	}
	target := cfg.URL
	for k, v := range variables {
		target = strings.ReplaceAll(target, "{"+k+"}", url.QueryEscape(v))
	}
	payload := map[string]string{}
	for _, p := range cfg.Params {
		if p.Type == "variable" {
			payload[p.Key] = variables[p.Value]
		} else {
			payload[p.Key] = p.Value
		}
	}
	go func() {
		client := &http.Client{Timeout: 8 * time.Second}
		method := strings.ToUpper(cfg.Method)
		if method == "" {
			method = http.MethodPost
		}
		var req *http.Request
		var err error
		if method == http.MethodGet {
			u, parseErr := url.Parse(target)
			if parseErr != nil {
				log.Printf("[webhook] invalid url: %v", parseErr)
				return
			}
			q := u.Query()
			for k, v := range payload {
				q.Set(k, v)
			}
			u.RawQuery = q.Encode()
			req, err = http.NewRequest(http.MethodGet, u.String(), nil)
		} else {
			body, _ := json.Marshal(payload)
			req, err = http.NewRequest(method, target, bytes.NewReader(body))
			if req != nil {
				req.Header.Set("Content-Type", "application/json")
			}
		}
		if err != nil {
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			log.Printf("[webhook] %s failed: %v", target, err)
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
	}()
}
