package core

import (
	"context"
	"os"
	"path/filepath"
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

// BOUNDED HARD AND STARTED AGAIN, SHE IS WHAT SHE WAS (ivx-controller, 25 December 2026: "a core with something in
// every state stream, bounded hard, restarted: she is what she was"). Something in her state, and of each kind MORE
// THAN ONE ROW (the bound keeps the newest row of a kind even where it is let loose: one row a kind would show
// nothing): two countdowns set (her timers, and the calls of them: her habits), a setting changed twice (what deserves
// her attention). Then every row of her history but the newest of each kind is bounded away, and her core is started
// again on the same log: both countdowns carry on, the setting holds as last changed, the calls are there for her
// habits. The state's streams have every row they had; and the history did go (or the test bounded nothing).
func TestBoundedHardAndStartedAgainSheIsWhatSheWas(t *testing.T) {
	r := newRig(t, tasks.All)
	homeCall(t, r.k, "home_timers", map[string]any{"intent": "SET", "minutes": 30, "subject": "the oven"})
	homeCall(t, r.k, "home_timers", map[string]any{"intent": "SET", "minutes": 10, "subject": "the eggs"})
	for _, weights := range []string{`{"place touched": 0.5}`, `{"place touched": 0}`} {
		if _, err := r.k.Action("attention", weights); err != nil {
			t.Fatal(err)
		}
	}
	r.stop()
	time.Sleep(300 * time.Millisecond)
	state := map[string]int{}
	for _, s := range []string{"timers", "settings", "call"} {
		if state[s] = streamRows(r.k, s); state[s] < 2 {
			t.Fatalf("%d rows in her state's stream %q before the bound: the test would show nothing", state[s], s)
		}
	}
	history := 0
	for _, s := range HistoryStreams {
		history += streamRows(r.k, s)
	}
	n, err := r.k.BoundLog(time.Millisecond, 1) // older than a millisecond, and beyond the newest one: all that may go
	if err != nil || n == 0 || int(n) >= history {
		t.Fatalf("bounded hard: %d deleted of %d rows of history, %v; want most of them, and the newest of each kind left", n, history, err)
	}
	for s, was := range state {
		if got := streamRows(r.k, s); got != was {
			t.Errorf("her state's stream %q has %d rows of %d after the bound", s, got, was)
		}
	}

	root, _ := filepath.Abs("../testdata/catalog")
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	k, err := Open(ctx, withHome(Config{Log: r.k.Log, Root: root, Metisc: os.Getenv("METISC"), Composed: true, Device: device{&r.k}, Code: "test"}))
	if err != nil {
		t.Fatalf("her core does not start on her bounded log: %v", err)
	}
	v := &voice{}
	k.SetVoice(v)
	go k.Run(ctx, 100*time.Millisecond)
	waitHeard(t, v, "the oven (in 30 min) carries on after a restart")
	if set := strings.Join(k.Timers.Set(), "; "); len(k.Timers.Set()) != 2 || !strings.Contains(set, "the oven") || !strings.Contains(set, "the eggs") {
		t.Errorf("her timers after the bound and the restart: %s; want the oven's and the eggs'", set)
	}
	k.loadSettings(ctx)
	if prefs := k.attendPrefs.Load(); prefs == nil || len(*prefs) != 1 {
		t.Errorf("her setting after the bound and the restart: %v, want the one weight she was given", prefs)
	} else if w, ok := (*prefs)["place touched"]; !ok || w != 0 {
		t.Errorf("her setting after the bound and the restart: %v", *prefs)
	}
	if !k.calledSince(loopRoute{plugin: "timers", verb: "SET"}, 0) {
		t.Error("the call of the countdown is not there for her habits after the bound and the restart")
	}
}
