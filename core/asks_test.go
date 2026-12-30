package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// rulesLine: the last line of her rules to her model, as her log has it.
func rulesLine(r *rig) string {
	var line string
	r.k.Log.Read(context.Background(), 0, func(e nlog.Event) error {
		var d struct{ Key, Text string }
		if json.Unmarshal(e.Data, &d) == nil && d.Key == "rules" {
			line = d.Text
		}
		return nil
	}, "view")
	return line
}

// WHY IT IS SO IS ASKED NO MORE ONCE THE LEVEL IS READ AS ANOTHER (revisor's case B, s-c1be9513, 2026-12-30: in a
// car "they do not know why the temperature is high" stood in her model's rules line for half an hour over a cabin
// read fair again). On her clock: the bedroom reads cold and the why of it is open; it is shown while the level is
// low, and gone once the level reads fair. CONTROLS: while the level is the one asked about, the why stands; a why of
// a level nobody reads (humidity here, never read) stands as it was.
func TestAnOpenWhyGoesWithItsLevel(t *testing.T) {
	h := newMemberHome(t)
	r := h.open(t)
	if r.k.gate == nil {
		t.Skip("no ontology to read")
	}
	h.cold(t, r)
	now := r.k.Cfg.Now()
	r.k.loop.mu.Lock()
	if r.k.loop.asks == nil {
		r.k.loop.asks = map[string]float64{}
	}
	r.k.loop.asks["why(temperature,low)"] = now + levelStands
	r.k.loop.asks["why(humidity,high)"] = now + levelStands
	r.k.loop.mu.Unlock()
	r.k.loopShow()
	line := rulesLine(r)
	if !strings.Contains(line, "why the temperature is low here") || !strings.Contains(line, "why the humidity is high here") {
		t.Fatalf("CONTROL: while the level is low the why stands: %q", line)
	}
	for c := 16.0; c <= 21; c++ {
		h.reads(t, r, "sensor.test_bedroom_temperature", c)
	}
	waitFor(t, "the temperature read fair here", func() bool { return r.k.loopLevel("temperature", "here") == "fair" })
	r.k.loopShow()
	line = rulesLine(r)
	if strings.Contains(line, "why the temperature is low") {
		t.Errorf("the cabin reads fair, and the why of low still stands: %q", line)
	}
	if !strings.Contains(line, "why the humidity is high here") {
		t.Errorf("CONTROL: a why of a level nobody reads went too: %q", line)
	}
	r.k.loop.mu.Lock()
	_, kept := r.k.loop.asks["why(temperature,low)"]
	r.k.loop.mu.Unlock()
	if kept {
		t.Error("the why of low is still kept, to come back if it reads low again unasked")
	}
}
