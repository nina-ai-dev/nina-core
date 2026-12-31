package core

import (
	"testing"

	"github.com/nina-ai-dev/nina-core/tasks"
)

// QUIET ASKED IN WORDS (DNDAsked): her rules read quiet while it is on; nothing of it is kept with her settings; taking it
// back leaves the settings' own switch as it stands.
func TestQuietAskedInWordsIsForAWhile(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil || r.k.World == nil {
		t.Skip("no ontology")
	}
	if err := r.k.DNDAsked(true); err != nil {
		t.Fatal(err)
	}
	if v := r.k.dndView(); !r.k.quietNow() || v["now"] != true || v["asked"] != true || v["on"] != false {
		t.Errorf("asked: quiet %v, %v", r.k.quietNow(), v)
	}
	if _, rows := lastSettings(t, r.k); rows != 0 {
		t.Errorf("%d rows of settings: it is no setting", rows)
	}
	if err := r.k.DNDAsked(false); err != nil {
		t.Fatal(err)
	}
	if r.k.quietNow() {
		t.Error("taken back, and still quiet")
	}
	if err := r.k.DNDFrom(true, "settings"); err != nil {
		t.Fatal(err)
	}
	for _, on := range []bool{true, false} {
		if err := r.k.DNDAsked(on); err != nil {
			t.Fatal(err)
		}
		if !r.k.quietNow() {
			t.Errorf("asked %v: the settings' switch is on, and it is not quiet", on)
		}
	}
}
