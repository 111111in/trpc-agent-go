//
// Tencent is pleased to support the open source community by making trpc-agent-go available.
//
// Copyright (C) 2026 Tencent.  All rights reserved.
//
// trpc-agent-go is licensed under the Apache License Version 2.0.
//

package mcp

import (
	"strings"
	"sync"
	"time"

	mcp "trpc.group/trpc-go/trpc-mcp-go"
)

// toolCatalogCache belongs to one initialized client. Its notification handler
// can invalidate it without acquiring the session manager's lock.
type toolCatalogCache struct {
	mu       sync.Mutex
	version  catalogVersion
	snapshot *toolCatalogSnapshot
}

type catalogVersion struct {
	notification uint64
	refresh      uint64
}

type toolCatalogSnapshot struct {
	scope   string
	tools   []mcp.Tool
	version catalogVersion
	savedAt time.Time
}

func (c *toolCatalogCache) invalidate() {
	c.mu.Lock()
	c.version.notification++
	c.mu.Unlock()
}

func (c *toolCatalogCache) discard() {
	c.mu.Lock()
	c.version.notification++
	c.snapshot = nil
	c.mu.Unlock()
}

func (c *toolCatalogCache) beginRefresh() catalogVersion {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.version.refresh++
	return c.version
}

func (c *toolCatalogCache) store(scope string, version catalogVersion, tools []mcp.Tool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A notification or newer refresh may arrive while pages are in flight.
	if c.version == version {
		if tools == nil {
			tools = []mcp.Tool{}
		}
		c.snapshot = &toolCatalogSnapshot{scope: scope, tools: tools, version: version, savedAt: time.Now()}
	}
}

func (c *toolCatalogCache) lookup(scope string, maxAge time.Duration, allowStale bool) ([]mcp.Tool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	snapshot := c.snapshot
	if snapshot == nil || snapshot.scope != scope || time.Since(snapshot.savedAt) >= maxAge {
		return nil, false
	}
	if !allowStale && snapshot.version.notification != c.version.notification {
		return nil, false
	}
	return snapshot.tools, true
}

func isTemporaryCatalogError(err error) bool {
	// The SDK flattens the transport error into the ListTools error text.
	const prefix = "list tools request failed: "
	switch strings.TrimPrefix(err.Error(), prefix+mcp.ErrHTTPRequestFailed.Error()+": status code ") {
	case "500", "502", "503", "504":
		return true
	default:
		return false
	}
}
