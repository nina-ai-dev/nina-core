package core

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"

	nlog "github.com/nina-ai-dev/nina-core/log"
)

// What a press, a page and their end do to what is before them (Press, Shown, Over; attention.go), on her host's own
// part alone: with no rules everything drawn is taken, so these are the bookkeeping's cases. That a press is taken in
// a contest her rules weigh is nina-car's
// TestAPressIsNeverLostToWhatWasBeforeThem, on the car's own image.
func intentCore(t *testing.T) (*Core, *voice, *float64) {
	t.Helper()
	L, err := nlog.Open(filepath.Join(t.TempDir(), "nina.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { L.Close() })
	now, v := 1000.0, &voice{}
	k := &Core{Log: L, Cfg: Config{Now: func() float64 { return now }}}
	k.SetVoice(v)
	k.Cfg.ReadItem = func(_ context.Context, it Item) (Entry, error) {
		if it.ID == "gone" {
			return Entry{}, ErrGone
		}
		if it.ID == "deaf" {
			return Entry{}, errors.New("cannot tell now")
		}
		return Entry{Name: it.ID, Words: "the words of " + it.ID, Address: it.ID}, nil
	}
	return k, v, &now
}

func before(k *Core) string {
	e, ok := k.Pointing()
	if !ok {
		return ""
	}
	return e.ID
}

// The page in front is before them, and stays it: twenty minutes on, "start" is still about it and is not asked of.
// A finer touch on the page is what is before them then; the page closed ends both. CONTROL: a thing touched is asked
// of after two minutes, and is over after ten.
func TestThePageInFrontIsBeforeThemUntilItCloses(t *testing.T) {
	k, v, now := intentCore(t)
	ctx := context.Background()
	trip := Item{Skill: "navigation", Class: "journey", ID: "trip"}
	if _, err := k.Shown(ctx, trip, ViaRoom); err != nil || before(k) != "trip" {
		t.Fatalf("a page opened: %v, before them %q", err, before(k))
	}
	if last := v.context[len(v.context)-1]; !strings.Contains(last, "stands on the screen in front") || !strings.Contains(last, "Say nothing about it on your own") {
		t.Errorf("her voice's line of a page: %q", last)
	}
	*now += 1200
	if e, ask := k.ItFor("begin"); ask != "" || e.ID != "trip" {
		t.Errorf("twenty minutes on, the page still there: %q %q", e.ID, ask)
	}
	place := Item{Skill: "navigation", Class: "journey", ID: "place-3"}
	k.Point(ctx, place, ViaRoom)
	if e, ask := k.ItFor("begin"); ask != "" || e.ID != "place-3" {
		t.Errorf("a result touched on the page: %q %q", e.ID, ask)
	}
	k.Over("feeds") // CONTROL: another page's end is not this one's
	if before(k) != "place-3" {
		t.Errorf("another plugin's page closed: before them %q", before(k))
	}
	k.Over("navigation")
	if before(k) != "" || v.context[len(v.context)-1] != nothingBeforeLine {
		t.Errorf("the page closed: before them %q", before(k))
	}
	// CONTROL
	k.Point(ctx, place, ViaRoom)
	*now += lately + 1
	if _, ask := k.ItFor("begin"); !strings.Contains(ask, "Ask them first") {
		t.Errorf("CONTROL: touched two minutes ago: %q", ask)
	}
	*now += pointingFor
	if before(k) != "" {
		t.Errorf("CONTROL: touched long ago: %q", before(k))
	}
}

// A press on another page's thing takes the place of the page in front, and the page is before them again when the
// pressed thing is over. Of two that wait the newer comes back; one that is gone by then does not. CONTROL: with
// nothing beside, nothing comes back.
func TestWhatAPressTookThePlaceOfComesBack(t *testing.T) {
	k, v, now := intentCore(t)
	ctx := context.Background()
	k.Shown(ctx, Item{Skill: "feeds", Class: "statement", ID: "story-1"}, ViaRoom)
	if e, err := k.Press(ctx, Item{Skill: "diagnostics", Class: "statement", ID: "P0420"}, ViaRoom); err != nil || e.ID != "P0420" || before(k) != "P0420" {
		t.Fatalf("a press: %v %q, before them %q", err, e.ID, before(k))
	}
	k.Over("diagnostics")
	if before(k) != "story-1" || !strings.Contains(v.context[len(v.context)-1], "story-1") || k.pointing.until != math.Inf(1) {
		t.Fatalf("the pressed thing is over: before them %q until %v", before(k), k.pointing.until)
	}
	// a press on the page's own thing: the same item, touched now; the page still waits behind it
	k.Press(ctx, Item{Skill: "feeds", Class: "statement", ID: "story-1"}, ViaRoom)
	k.pointing.mu.Lock()
	n := k.pointing.n
	k.pointing.mu.Unlock()
	if k.endPointing(n) {
		k.comeBack()
	}
	if before(k) != "story-1" || k.pointing.how != "shown" {
		t.Errorf("the touch over, the page still there: %q, %s", before(k), k.pointing.how)
	}
	// a timer that rang, set still, then one that is not
	set := true
	ring := func() Entry {
		return Entry{Item: Item{Skill: "timers", Class: "timer", ID: "k1"}, Name: "pasta", There: func() bool { return set }}
	}
	k.Over("feeds")
	k.attendTo(ring(), "rang", "the timer itself")
	k.Press(ctx, Item{Skill: "feeds", Class: "feed", ID: "news"}, ViaRoom)
	*now += 5
	k.Over("feeds")
	if before(k) != "k1" || k.pointing.at != *now-5 {
		t.Errorf("a ringing timer after a press: before them %q, since %v", before(k), k.pointing.at)
	}
	k.Press(ctx, Item{Skill: "feeds", Class: "feed", ID: "news"}, ViaRoom)
	set = false
	k.Over("feeds")
	if before(k) != "" {
		t.Errorf("CONTROL: a timer that is over came back: %q", before(k))
	}
}

// A press on a thing its provider does not have, or cannot read now, changes nothing before them.
func TestAPressOnWhatIsNotThereChangesNothing(t *testing.T) {
	k, v, _ := intentCore(t)
	ctx := context.Background()
	k.Shown(ctx, Item{Skill: "feeds", Class: "statement", ID: "story-1"}, ViaRoom)
	lines := len(v.context)
	for _, id := range []string{"gone", "deaf", ""} {
		if _, err := k.Press(ctx, Item{Skill: "feeds", Class: "statement", ID: id}, ViaRoom); err == nil {
			t.Errorf("%q was put before them", id)
		}
		if _, err := k.Shown(ctx, Item{Skill: "feeds", Class: "statement", ID: id}, ViaRoom); err == nil {
			t.Errorf("%q was put before them as a page", id)
		}
	}
	if before(k) != "story-1" || len(v.context) != lines {
		t.Errorf("before them %q, %d lines more", before(k), len(v.context)-lines)
	}
}
