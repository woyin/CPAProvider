package main

import (
	"testing"
	"time"
)

func TestKeyPoolRoundRobinAndQuarantine(t *testing.T) {
	p := &keyPool{states: make(map[string]keyState), next: make(map[string]int)}
	keys := []string{"a", "b"}
	first := p.ordered("provider", keys, time.Now())
	second := p.ordered("provider", keys, time.Now())
	if first[0] != "a" || second[0] != "b" {
		t.Fatalf("round robin = %#v then %#v", first, second)
	}
	p.quarantine("provider", "a", 429, time.Now())
	available := p.ordered("provider", keys, time.Now())
	if len(available) != 1 || available[0] != "b" {
		t.Fatalf("quarantined key remained available: %#v", available)
	}
	p.success("provider", "a")
	if got := p.ordered("provider", keys, time.Now()); len(got) != 2 {
		t.Fatalf("reset key state = %#v", got)
	}
}
