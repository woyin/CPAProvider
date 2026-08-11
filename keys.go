package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

type keyPool struct {
	mu     sync.Mutex
	states map[string]keyState
	next   map[string]int
}

type keyState struct {
	Failures int
	Until    time.Time
}

var credentials = &keyPool{states: make(map[string]keyState), next: make(map[string]int)}

func (p *keyPool) reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.states = make(map[string]keyState)
	p.next = make(map[string]int)
}

func (p *keyPool) ordered(provider string, keys []string, now time.Time) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(keys) == 0 {
		return nil
	}
	start := p.next[provider] % len(keys)
	p.next[provider] = (start + 1) % len(keys)
	out := make([]string, 0, len(keys))
	for offset := 0; offset < len(keys); offset++ {
		key := keys[(start+offset)%len(keys)]
		state := p.states[keyIdentity(provider, key)]
		if state.Until.After(now) {
			continue
		}
		out = append(out, key)
	}
	return out
}

func (p *keyPool) quarantine(provider, key string, status int, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	id := keyIdentity(provider, key)
	state := p.states[id]
	state.Failures++
	backoff := time.Second * time.Duration(1<<min(state.Failures-1, 8))
	if status == 401 || status == 403 {
		backoff = 5 * time.Minute
	}
	if backoff > maxKeyBackoff() {
		backoff = maxKeyBackoff()
	}
	state.Until = now.Add(backoff)
	p.states[id] = state
}

func (p *keyPool) success(provider, key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.states, keyIdentity(provider, key))
}

func (p *keyPool) allQuarantined(provider string, keys []string, now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	var earliest time.Time
	for _, key := range keys {
		state := p.states[keyIdentity(provider, key)]
		if state.Until.After(now) && (earliest.IsZero() || state.Until.Before(earliest)) {
			earliest = state.Until
		}
	}
	if earliest.IsZero() {
		return 0
	}
	return time.Until(earliest)
}

func keyIdentity(provider, key string) string {
	digest := sha256.Sum256([]byte(key))
	return provider + ":" + hex.EncodeToString(digest[:8])
}

func keyLabel(provider, key string) string {
	return fmt.Sprintf("%s/%s", provider, keyIdentity(provider, key)[len(provider)+1:])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxKeyBackoff() time.Duration {
	return maxKeyBackoffSecs * time.Second
}
