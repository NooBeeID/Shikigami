package main

import (
	"encoding/base64"
	"encoding/json"
	"sync"
	"testing"
	"time"
)

type emitted struct {
	topic   string
	payload json.RawMessage
}

func collect() (func(string, ...any), func() []emitted) {
	var mu sync.Mutex
	var got []emitted
	emit := func(_ string, data ...any) {
		m := data[0].(map[string]any)
		mu.Lock()
		got = append(got, emitted{m["topic"].(string), m["payload"].(json.RawMessage)})
		mu.Unlock()
	}
	return emit, func() []emitted { mu.Lock(); defer mu.Unlock(); return append([]emitted(nil), got...) }
}

func outPayload(s string, off uint64) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"data": base64.StdEncoding.EncodeToString([]byte(s)), "offset": off})
	return b
}

func decode(t *testing.T, p json.RawMessage) (string, uint64) {
	t.Helper()
	var v struct {
		Data   string `json:"data"`
		Offset uint64 `json:"offset"`
	}
	if err := json.Unmarshal(p, &v); err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(v.Data)
	return string(raw), v.Offset
}

func TestCoalesceMergesChunksPerTopic(t *testing.T) {
	emit, got := collect()
	c := newOutputCoalescer(emit)
	c.relay("session.output.a", outPayload("he", 2))
	c.relay("session.output.a", outPayload("llo", 5))
	c.relay("session.output.b", outPayload("x", 1))
	time.Sleep(3 * coalesceInterval)
	g := got()
	if len(g) != 2 {
		t.Fatalf("want 2 events, got %d", len(g))
	}
	if d, off := decode(t, g[0].payload); g[0].topic != "session.output.a" || d != "hello" || off != 5 {
		t.Fatalf("a: %q %d", d, off)
	}
}

func TestCoalesceKeepsOrderWithOtherEvents(t *testing.T) {
	emit, got := collect()
	c := newOutputCoalescer(emit)
	c.relay("session.output.a", outPayload("bye", 3))
	c.relay("session.exit", json.RawMessage(`{"id":"a"}`))
	g := got()
	if len(g) != 2 || g[0].topic != "session.output.a" || g[1].topic != "session.exit" {
		t.Fatalf("urutan salah: %+v", g)
	}
}

func TestCoalesceBoundsPendingMemory(t *testing.T) {
	emit, got := collect()
	c := newOutputCoalescer(emit)
	chunk := make([]byte, 1<<20)
	for i := 0; i < 10; i++ {
		c.relay("session.output.a", outPayload(string(chunk), uint64(i+1)<<20))
	}
	c.flush()
	g := got()
	if len(g) == 0 {
		t.Fatal("tidak ada event")
	}
	for _, e := range g {
		if d, _ := decode(t, e.payload); len(d) > maxPendingOutput {
			t.Fatalf("event %d byte melebihi batas %d", len(d), maxPendingOutput)
		}
	}
	if _, off := decode(t, g[len(g)-1].payload); off != 10<<20 {
		t.Fatalf("offset terakhir %d", off)
	}
}
