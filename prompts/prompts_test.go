package prompts

import (
	"strings"
	"testing"

	"github.com/nina-ai-dev/nina-core/dialoguegate"
)

// The part a host takes names every force and addressee her gate knows, and each of the gate's arguments, and has no
// slot of Nina Live's charter in it.
func TestActsIsTheGatesPartOfTheProtocol(t *testing.T) {
	a := Acts()
	if !strings.HasPrefix(a, "Acts:") || !strings.Contains(a, "These belong to the call you make") {
		t.Fatalf("not the part from Acts to its last line: %.80q … %d bytes", a, len(a))
	}
	for _, f := range dialoguegate.Forces {
		if !strings.Contains(a, "\n- "+f+":") {
			t.Errorf("no line for the force %q", f)
		}
	}
	for _, w := range append([]string{"`act`", "`" + dialoguegate.SaidTo + "`", "`evidence`", "`also`"}, dialoguegate.Addressees...) {
		if !strings.Contains(a, w) {
			t.Errorf("%s is not explained", w)
		}
	}
	if strings.Contains(a, "{{") || strings.Contains(a, "The time:") {
		t.Errorf("more than the part: %q", a)
	}
}
