package service

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	"xxgkami/backend/internal/model"
)

// PluginService implements the roadmap "插件系统": a hook-based extension
// registry. Plugins receive JSON events over HTTP and can be enabled/disabled
// without restarting the core service.
type PluginService struct{ Core *Core }

var PluginHooks = []string{"card.created", "card.used", "order.completed", "user.registered", "payment.notify", "maintenance.start"}

func (p *PluginService) List() []model.Plugin {
	var rows []model.Plugin
	p.Core.DB.Order("id ASC").Find(&rows)
	return rows
}

func (p *PluginService) Create(req model.PluginRequest) (*model.Plugin, error) {
	if req.Name == "" {
		return nil, NewAppError(400, "插件名称不能为空")
	}
	now := time.Now()
	status := 1
	if req.Status != nil {
		status = *req.Status
	}
	plugin := model.Plugin{Name: req.Name, Version: req.Version, Description: req.Description,
		Author: req.Author, EntryURL: req.EntryURL, HookEvents: req.HookEvents.String(), Config: req.Config,
		Status: status, CreateTime: &now, UpdateTime: &now}
	if err := p.Core.DB.Create(&plugin).Error; err != nil {
		return nil, err
	}
	return &plugin, nil
}

func (p *PluginService) Update(id uint, req model.PluginRequest) error {
	var plugin model.Plugin
	if err := p.Core.DB.First(&plugin, id).Error; err != nil {
		return NewAppError(404, "插件不存在")
	}
	updates := map[string]any{"update_time": time.Now()}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Version != "" {
		updates["version"] = req.Version
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.Author != "" {
		updates["author"] = req.Author
	}
	if req.EntryURL != "" {
		updates["entry_url"] = req.EntryURL
	}
	if req.HookEvents != nil {
		updates["hook_events"] = req.HookEvents.String()
	}
	if req.Config != "" {
		updates["config"] = req.Config
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	return p.Core.DB.Model(&plugin).Updates(updates).Error
}

func (p *PluginService) Delete(id uint) error {
	return p.Core.DB.Delete(&model.Plugin{}, id).Error
}

func (p *PluginService) Toggle(id uint, enabled bool) error {
	status := 0
	if enabled {
		status = 1
	}
	return p.Core.DB.Model(&model.Plugin{}).Where("id = ?", id).Update("status", status).Error
}

// Dispatch asynchronously delivers an event to all subscribed plugins.
func (p *PluginService) Dispatch(event string, payload map[string]any) {
	if p == nil || p.Core == nil {
		return
	}
	if (&SettingsService{Core: p.Core}).Get("plugin_enabled", "true") != "true" {
		return
	}
	var plugins []model.Plugin
	p.Core.DB.Where("status = 1").Find(&plugins)
	for _, plugin := range plugins {
		if plugin.EntryURL == "" || !hookMatches(plugin.HookEvents, event) {
			continue
		}
		body, _ := json.Marshal(map[string]any{"event": event, "timestamp": time.Now().Unix(), "data": payload})
		go func(url string, data []byte) {
			client := &http.Client{Timeout: 5 * time.Second}
			resp, err := client.Post(url, "application/json", bytes.NewReader(data))
			if err != nil {
				log.Printf("[plugin] dispatch to %s failed: %v", url, err)
				return
			}
			resp.Body.Close()
		}(plugin.EntryURL, body)
	}
}

func hookMatches(hooks, event string) bool {
	for _, h := range strings.Split(hooks, ",") {
		if strings.TrimSpace(h) == event || strings.TrimSpace(h) == "*" {
			return true
		}
	}
	return false
}
