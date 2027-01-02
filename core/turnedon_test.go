package core

import (
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
)

// A rule speaks of the class; her voice gets the name of the thing that was asked for with it. CONTROLS: the name is the
// class, and nothing was named: as before.
func TestADeedTurnedAwayNamesTheThingAskedFor(t *testing.T) {
	const rule = "I cannot open the door from here as the car is now."
	o := ontolink.Outcome{Status: "declined", Reason: "not_allowed", Deed: "open", Class: "door", Said: rule}
	for thing, want := range map[string]string{
		"hood": `Not done, for "hood": ` + rule + ` (That is the rule for all of its kind: say it of "hood", as they did.) Say so; do not try another way.`,
		"door": "Not done: " + rule + " Say so; do not try another way.",
		"":     "Not done: " + rule + " Say so; do not try another way.",
	} {
		if st, got := packageWordsOn(thing, "cabin", "CABIN_OPEN", o, "", nil); st != "refused" || got != want {
			t.Errorf("%q: %s %q, want %q", thing, st, got, want)
		}
	}
	if got := turnedOn("driver's door", rule); got == "Not done: "+rule {
		t.Error("which door is not said")
	}
	o.Said = "" // no sentence: as packageWords has it
	_, got := packageWordsOn("hood", "cabin", "CABIN_OPEN", o, "", nil)
	if _, want := packageWords("cabin", "CABIN_OPEN", o, "", nil); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
