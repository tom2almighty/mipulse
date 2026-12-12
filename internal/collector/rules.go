package collector

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/tom2almighty/mipulse/internal/mihomo"
	"github.com/tom2almighty/mipulse/internal/storage"
)

func triggerRulePoll(rt *backendRuntime) {
	if rt == nil || rt.rulesTrigger == nil {
		return
	}
	select {
	case rt.rulesTrigger <- struct{}{}:
	default:
	}
}

func triggerRulePollForce(rt *backendRuntime) {
	if rt == nil || rt.rulesForceTrigger == nil {
		return
	}
	select {
	case rt.rulesForceTrigger <- struct{}{}:
	default:
	}
}

func (c *CollectorService) runRulesPollLoop(ctx context.Context, backendID int64, rt *backendRuntime) {
	defer close(rt.rulesDone)

	ticker := time.NewTicker(rulesPollInterval)
	defer ticker.Stop()

	// Initial probe once backend starts.
	c.pollBackendRules(ctx, backendID, rt, false)

	for {
		select {
		case <-ctx.Done():
			return
		case <-rt.rulesForceTrigger:
			c.pollBackendRules(ctx, backendID, rt, true)
		case <-rt.rulesTrigger:
			c.pollBackendRules(ctx, backendID, rt, false)
		case <-ticker.C:
			// Skip polling when the backend has been completely idle since the last successful sync.
			if rt.hasCompletedInitialPoll.Load() && !rt.hasActivitySincePoll.Load() {
				continue
			}
			c.pollBackendRules(ctx, backendID, rt, false)
		}
	}
}

func (c *CollectorService) pollBackendRules(ctx context.Context, backendID int64, rt *backendRuntime, force bool) {
	rt.rulesMu.Lock()
	defer rt.rulesMu.Unlock()

	if !force && !rt.lastRulesPollAt.IsZero() && time.Since(rt.lastRulesPollAt) < rulesManualMinInterval {
		return
	}
	if !force && rt.hasCompletedInitialPoll.Load() && !rt.hasActivitySincePoll.Load() {
		return
	}

	c.mu.RLock()
	ctrl := mihomo.ControllerSettings{
		URL:    rt.record.URL,
		Secret: rt.record.Secret,
	}
	c.mu.RUnlock()

	if strings.TrimSpace(ctrl.URL) == "" {
		return
	}

	// Consume activity flag before request; restore on failure so the next tick retries.
	hadActivity := rt.hasActivitySincePoll.Swap(false)

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	resp, err := c.client.Rules(reqCtx, ctrl)
	if err == nil {
		if provResp, pErr := c.client.RuleProviders(reqCtx, ctrl); pErr == nil && len(provResp.Providers) > 0 {
			rt.ruleProviders = provResp.Providers
			for i := range resp.Rules {
				if resp.Rules[i].Size < 0 && strings.EqualFold(strings.TrimSpace(resp.Rules[i].Type), "RuleSet") {
					if p, ok := provResp.Providers[strings.TrimSpace(resp.Rules[i].Payload)]; ok && p.RuleCount >= 0 {
						resp.Rules[i].Size = p.RuleCount
					}
				}
			}
		}
	}
	cancel()
	if err != nil {
		if hadActivity {
			rt.hasActivitySincePoll.Store(true)
		}
		return
	}

	now := time.Now()
	rt.lastRulesPollAt = now
	rt.hasCompletedInitialPoll.Store(true)
	c.processRulesSnapshotLocked(backendID, rt, resp.Rules, now)
}

// SyncRulesNow immediately polls /rules for the selected backend (or all enabled backends),
// bypassing the idle check so manual refreshes reflect current kernel counters.
func (c *CollectorService) SyncRulesNow(ctx context.Context, backendID *int64) {
	c.mu.RLock()
	var targets []*backendRuntime
	if backendID != nil && *backendID > 0 {
		if rt, ok := c.runtimes[*backendID]; ok {
			targets = append(targets, rt)
		}
	} else {
		for _, rt := range c.runtimes {
			targets = append(targets, rt)
		}
	}
	c.mu.RUnlock()

	for _, rt := range targets {
		c.pollBackendRules(ctx, rt.record.ID, rt, true)
	}
}

func clampUint64ToInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v)
}

func timeToUnixMs(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	ms := t.UnixMilli()
	if ms <= 0 {
		return 0
	}
	return ms
}

// processRulesSnapshotLocked merges duplicate rule keys, computes hit/miss deltas against active baselines,
// records non-zero increments into the in-memory minute bucket buffer, and syncs rule_catalog when changed.
// Caller must hold rt.rulesMu.
func (c *CollectorService) processRulesSnapshotLocked(backendID int64, rt *backendRuntime, rules []mihomo.RawRule, now time.Time) {
	if !rt.rulesCatalogLoaded {
		if catalog, err := c.store.LoadRuleCatalog(backendID); err == nil {
			for _, item := range catalog {
				if !item.Active {
					continue
				}
				k := RuleKey{RuleType: item.RuleType, Payload: item.Payload, Proxy: item.Proxy}
				rt.lastRules[k] = ruleBaseline{
					rawHit:     item.RawHit,
					rawMiss:    item.RawMiss,
					lastHitAt:  item.LastHitAt,
					lastMissAt: item.LastMissAt,
					ruleIndex:  item.RuleIndex,
					size:       item.Size,
					disabled:   item.Disabled,
					active:     true,
				}
			}
		}
		rt.rulesCatalogLoaded = true
	}

	var hasExtra bool
	for _, r := range rules {
		if r.Extra != nil {
			hasExtra = true
			break
		}
	}

	nowMs := now.UnixMilli()

	if len(rules) > 0 && !hasExtra {
		c.mu.Lock()
		if cur, ok := c.runtimes[backendID]; ok {
			cur.status.RulesSupported = false
			cur.status.LastRulesSyncMs = nowMs
		}
		c.mu.Unlock()
		return
	}

	bucketStart := (nowMs / 60_000) * 60_000
	bucketEnd := bucketStart + 60_000

	type mergedRule struct {
		key        RuleKey
		ruleIndex  int
		size       int
		disabled   bool
		rawHit     int64
		rawMiss    int64
		lastHitAt  int64
		lastMissAt int64
	}

	merged := make(map[RuleKey]*mergedRule, len(rules))
	order := make([]RuleKey, 0, len(rules))

	for _, r := range rules {
		if r.Extra == nil {
			continue
		}
		rtName := strings.TrimSpace(r.Type)
		if rtName == "" {
			rtName = "Unknown"
		}
		payload := strings.TrimSpace(r.Payload)
		proxy := strings.TrimSpace(r.Proxy)
		if proxy == "" {
			proxy = mihomo.DirectOutbound
		}
		k := RuleKey{RuleType: rtName, Payload: payload, Proxy: proxy}
		hit := clampUint64ToInt64(r.Extra.HitCount)
		miss := clampUint64ToInt64(r.Extra.MissCount)
		hitAt := timeToUnixMs(r.Extra.HitAt)
		missAt := timeToUnixMs(r.Extra.MissAt)

		cur, exists := merged[k]
		if !exists {
			cur = &mergedRule{
				key:        k,
				ruleIndex:  r.Index,
				size:       r.Size,
				disabled:   r.Extra.Disabled,
				rawHit:     hit,
				rawMiss:    miss,
				lastHitAt:  hitAt,
				lastMissAt: missAt,
			}
			merged[k] = cur
			order = append(order, k)
		} else {
			if r.Index < cur.ruleIndex {
				cur.ruleIndex = r.Index
			}
			if r.Size >= 0 && cur.size < 0 {
				cur.size = r.Size
			}
			cur.disabled = cur.disabled && r.Extra.Disabled
			cur.rawHit += hit
			cur.rawMiss += miss
			if hitAt > cur.lastHitAt {
				cur.lastHitAt = hitAt
			}
			if missAt > cur.lastMissAt {
				cur.lastMissAt = missAt
			}
		}
	}

	var catalogEntries []storage.RuleCatalogEntry
	var deltas []storage.RuleHitBucketEntry
	catalogChanged := len(rt.lastRules) != len(merged)

	for _, k := range order {
		m := merged[k]
		prev, seen := rt.lastRules[k]

		var dHit, dMiss int64
		if seen {
			if m.rawHit >= prev.rawHit {
				dHit = m.rawHit - prev.rawHit
			} else {
				// Kernel restarted or reloaded config and reset rule counters.
				dHit = m.rawHit
			}
			if m.rawMiss >= prev.rawMiss {
				dMiss = m.rawMiss - prev.rawMiss
			} else {
				dMiss = m.rawMiss
			}
		}

		if dHit > 0 || dMiss > 0 {
			hitAt := m.lastHitAt
			if dHit > 0 && hitAt == 0 {
				hitAt = nowMs
			}
			deltas = append(deltas, storage.RuleHitBucketEntry{
				BackendID:   backendID,
				BucketStart: bucketStart,
				BucketEnd:   bucketEnd,
				RuleType:    k.RuleType,
				Payload:     k.Payload,
				Proxy:       k.Proxy,
				HitCount:    dHit,
				MissCount:   dMiss,
				LastHitAt:   hitAt,
			})
		}

		effLastHit := m.lastHitAt
		if prev.lastHitAt > effLastHit {
			effLastHit = prev.lastHitAt
		}
		effLastMiss := m.lastMissAt
		if prev.lastMissAt > effLastMiss {
			effLastMiss = prev.lastMissAt
		}

		if !seen ||
			prev.ruleIndex != m.ruleIndex ||
			prev.size != m.size ||
			prev.disabled != m.disabled ||
			prev.rawHit != m.rawHit ||
			prev.rawMiss != m.rawMiss ||
			effLastHit != prev.lastHitAt ||
			effLastMiss != prev.lastMissAt {
			catalogChanged = true
		}

		catalogEntries = append(catalogEntries, storage.RuleCatalogEntry{
			BackendID:  backendID,
			RuleType:   k.RuleType,
			Payload:    k.Payload,
			Proxy:      k.Proxy,
			RuleIndex:  m.ruleIndex,
			Size:       m.size,
			Disabled:   m.disabled,
			Active:     true,
			RawHit:     m.rawHit,
			RawMiss:    m.rawMiss,
			LastHitAt:  effLastHit,
			LastMissAt: effLastMiss,
			UpdatedAt:  nowMs,
		})
	}

	if catalogChanged {
		if err := c.store.SyncRuleCatalog(backendID, catalogEntries); err != nil {
			return
		}
	}

	// Keep only currently active rules in memory to bound footprint across profile switches.
	nextLast := make(map[RuleKey]ruleBaseline, len(catalogEntries))
	for _, ce := range catalogEntries {
		k := RuleKey{RuleType: ce.RuleType, Payload: ce.Payload, Proxy: ce.Proxy}
		nextLast[k] = ruleBaseline{
			rawHit:     ce.RawHit,
			rawMiss:    ce.RawMiss,
			lastHitAt:  ce.LastHitAt,
			lastMissAt: ce.LastMissAt,
			ruleIndex:  ce.RuleIndex,
			size:       ce.Size,
			disabled:   ce.Disabled,
			active:     true,
		}
	}
	rt.lastRules = nextLast

	c.mu.Lock()
	if cur, ok := c.runtimes[backendID]; ok {
		if hasExtra {
			cur.status.RulesSupported = true
		}
		cur.status.LastRulesSyncMs = nowMs
	}
	for _, d := range deltas {
		bk := RuleBucketKey{
			BackendID:   d.BackendID,
			BucketStart: d.BucketStart,
			RuleType:    d.RuleType,
			Payload:     d.Payload,
			Proxy:       d.Proxy,
		}
		cur, exists := c.ruleBuffer[bk]
		if !exists {
			cur = d
		} else {
			cur.HitCount += d.HitCount
			cur.MissCount += d.MissCount
			if d.LastHitAt > cur.LastHitAt {
				cur.LastHitAt = d.LastHitAt
			}
		}
		c.ruleBuffer[bk] = cur
	}
	c.mu.Unlock()

	if len(deltas) > 0 || catalogChanged {
		c.BumpDataVersion()
	}
}

func (c *CollectorService) flushRuleMatching(pred func(storage.RuleHitBucketEntry) bool) error {
	c.mu.RLock()
	type snapItem struct {
		key   RuleBucketKey
		entry storage.RuleHitBucketEntry
	}
	var items []snapItem
	for k, e := range c.ruleBuffer {
		if pred(e) {
			items = append(items, snapItem{key: k, entry: e})
		}
	}
	c.mu.RUnlock()

	if len(items) == 0 {
		return nil
	}

	entries := make([]storage.RuleHitBucketEntry, len(items))
	for i, it := range items {
		entries[i] = it.entry
	}
	if err := c.store.FlushRuleHitBuckets(entries); err != nil {
		return err
	}

	c.mu.Lock()
	for _, it := range items {
		cur, ok := c.ruleBuffer[it.key]
		if !ok {
			continue
		}
		if cur.HitCount <= it.entry.HitCount && cur.MissCount <= it.entry.MissCount {
			delete(c.ruleBuffer, it.key)
		} else {
			if cur.HitCount >= it.entry.HitCount {
				cur.HitCount -= it.entry.HitCount
			} else {
				cur.HitCount = 0
			}
			if cur.MissCount >= it.entry.MissCount {
				cur.MissCount -= it.entry.MissCount
			} else {
				cur.MissCount = 0
			}
			c.ruleBuffer[it.key] = cur
		}
	}
	c.mu.Unlock()
	return nil
}
