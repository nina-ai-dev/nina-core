package core

import (
	"strings"
	"testing"
	"time"

	"github.com/nina-ai-dev/nina-core/tasks"
)

// HER SETTINGS ARE IN FORCE FROM HER FIRST MOMENT. They are read from her log when her voice is attached, at once:
// the switch her settings page shows, the name she answers to, her attention settings. (Until 25 December 2026 they
// were read five seconds later, on the line that tells her open records to a screen that came late: for those five
// seconds after every start her page showed do not disturb off and her saved name was not in force. That line
// stays, and reads them once more: for such a screen, and for a part attached after her voice.)
// CONTROL: a log with no settings: the defaults.
func TestHerSettingsAreReadWhenHerVoiceIsAttached(t *testing.T) {
	r := newRig(t, tasks.All)
	if on := r.k.dndView()["on"]; on != false {
		t.Fatalf("CONTROL: do not disturb with nothing in her log: %v", on)
	}
	if done, err := r.k.Action("name", "Vera"); !done || err != nil {
		t.Fatal(done, err)
	}
	if err := r.k.DNDFrom(true, "settings"); err != nil {
		t.Fatal(err)
	}
	// her next start on this log: nothing in her mind yet, and a voice nothing was said to
	r.k.mu.Lock()
	r.k.settings = Settings{}
	r.k.mu.Unlock()
	v := &voice{}
	began := time.Now()
	r.k.SetVoice(v)
	took := time.Since(began)
	if on := r.k.dndView()["on"]; on != true {
		t.Errorf("right after her voice was attached do not disturb is %v: her log's last is on", on)
	}
	v.mu.Lock()
	told := strings.Join(v.context, "\n")
	v.mu.Unlock()
	if !strings.Contains(told, "Vera") {
		t.Errorf("right after her voice was attached it was not told her name: %q", told)
	}
	if took > time.Second {
		t.Errorf("attaching her voice took %v", took)
	}
}
