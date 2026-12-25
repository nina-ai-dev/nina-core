package core

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// streamRows: how many rows of a stream her log has.
func streamRows(k *Core, stream string) (n int) {
	k.Log.Read(context.Background(), 0, func(nlog.Event) error { n++; return nil }, stream)
	return n
}

// HER LOG'S HISTORY IS BOUNDED, HER STATE NEVER. Rows of forty days ago in a history stream (tick) and in a state
// stream (timers): bounded at thirty days, the old history is gone and the old state is all there. The streams her
// core replays at its start are marked as her state by her log, and none of them is named as history. And if one
// ever is named by mistake, her log refuses and deletes nothing at all, in words that name it.
func TestHerLogsHistoryIsBoundedAndHerStateNever(t *testing.T) {
	r := newRig(t, tasks.All)
	k := r.k
	k.loadSettings(context.Background()) // her host's call at her start (her settings: the last ones of her log)
	state := k.Log.Replayed()
	for _, s := range []string{"call", "held", "music", "routines", "settings", "timers"} { // what this rig's core replays
		if !slices.Contains(state, s) {
			t.Errorf("her core replays %q at its start and her log does not know it as her state: %v", s, state)
		}
	}
	for _, s := range HistoryStreams {
		if slices.Contains(state, s) {
			t.Errorf("%q is named as history, and her core replays it at its start", s)
		}
	}
	old := k.Cfg.Now() - 40*24*3600
	for i := 0; i < 5; i++ {
		k.Log.Append(old, "tick", "tick-said", "", "", map[string]int{"i": i}, 1)
		k.Log.Append(old, "timers", "noted", "", "", map[string]int{"i": i}, 1) // a kind her timers do not read: only a row
	}
	k.Log.Append(k.Cfg.Now(), "tick", "tick-said", "", "", map[string]int{"i": 99}, 1)
	ticks, timers := streamRows(k, "tick"), streamRows(k, "timers")

	// one of her state's streams named by mistake: refused whole
	was := HistoryStreams
	HistoryStreams = append(slices.Clone(was), "timers")
	n, err := k.BoundLog(30*24*time.Hour, 0)
	HistoryStreams = was
	if err == nil || !strings.Contains(err.Error(), `"timers"`) || n != 0 || streamRows(k, "tick") != ticks || streamRows(k, "timers") != timers {
		t.Fatalf("a state stream named as history: %d deleted, %v; tick %d of %d, timers %d of %d; want it refused, nothing deleted",
			n, err, streamRows(k, "tick"), ticks, streamRows(k, "timers"), timers)
	}

	n, err = k.BoundLog(30*24*time.Hour, 0)
	if err != nil || n < 5 {
		t.Fatalf("bounded at thirty days: %d deleted, %v; want the five old rows of tick at least", n, err)
	}
	if got := streamRows(k, "tick"); got != ticks-5 {
		t.Errorf("tick has %d rows of %d: the five of forty days ago should be gone and no other", got, ticks)
	}
	if got := streamRows(k, "timers"); got != timers {
		t.Errorf("timers has %d rows of %d: her state was bounded", got, timers)
	}
	// CONTROL: no bound given, nothing goes
	if n, err := k.BoundLog(0, 0); n != 0 || err != nil {
		t.Errorf("CONTROL: no bound given: %d deleted, %v", n, err)
	}
}
