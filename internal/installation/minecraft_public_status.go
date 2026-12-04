package installation

import (
	"encoding/json"
	"math"
	"strconv"
	"sync"
	"time"
)

const minecraftPublicMaxTTL = 10 * time.Minute

type minecraftPublicMax struct {
	fingerprint string
	maximum     *int
	until       time.Time
}
type minecraftPublicStatusCache struct {
	mu      sync.Mutex
	entries map[string]*minecraftPublicMax
	now     func() time.Time
}
type minecraftPublicStatusToken struct {
	serviceID string
	entry     *minecraftPublicMax
}

func (c *minecraftPublicStatusCache) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}
func (c *minecraftPublicStatusCache) token(id, fingerprint string) minecraftPublicStatusToken {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]*minecraftPublicMax{}
	}
	entry := c.entries[id]
	if entry == nil || entry.fingerprint != fingerprint {
		if entry == nil && len(c.entries) >= 256 {
			for key := range c.entries {
				delete(c.entries, key)
				break
			}
		}
		entry = &minecraftPublicMax{fingerprint: fingerprint}
		c.entries[id] = entry
	}
	return minecraftPublicStatusToken{serviceID: id, entry: entry}
}
func (c *minecraftPublicStatusCache) maximum(token minecraftPublicStatusToken) any {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := c.entries[token.serviceID]
	if entry != token.entry || entry.maximum == nil || !c.clock().Before(entry.until) {
		return nil
	}
	return *entry.maximum
}
func (c *minecraftPublicStatusCache) invalidate(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, id)
}
func publicMinecraftMaximum(raw any) (int, bool) {
	var value float64
	switch v := raw.(type) {
	case int:
		value = float64(v)
	case int64:
		value = float64(v)
	case float64:
		value = v
	case json.Number:
		n, err := v.Float64()
		if err != nil {
			return 0, false
		}
		value = n
	case string:
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, false
		}
		value = float64(n)
	default:
		return 0, false
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value || value < 0 || value > 100000 {
		return 0, false
	}
	return int(value), true
}

// Only the public limit enters this cache; properties and RCON credentials are never retained.
func (c *minecraftPublicStatusCache) remember(token minecraftPublicStatusToken, operation string, data map[string]any) {
	var raw any
	switch operation {
	case "minecraft.status.read":
		raw = data["max"]
	case "minecraft.config.read":
		values, ok := data["values"].(map[string]any)
		if !ok {
			return
		}
		raw = values["max-players"]
	default:
		return
	}
	maximum, valid := publicMinecraftMaximum(raw)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries[token.serviceID] != token.entry {
		return
	}
	if valid {
		token.entry.maximum = &maximum
		token.entry.until = c.clock().Add(minecraftPublicMaxTTL)
	} else if operation == "minecraft.config.read" {
		token.entry.maximum = nil
		token.entry.until = time.Time{}
	}
}
func (m *Manager) invalidateMinecraftPublicStatus(id string) { m.minecraftPresentation.invalidate(id) }
