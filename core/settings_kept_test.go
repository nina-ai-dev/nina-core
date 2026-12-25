package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// holdLog: another writer holds her log's file (a backup, a second program, a disc that answers no more): her rows
// cannot be written until it lets go. Each write of hers waits her log's five seconds first.
func holdLog(t *testing.T, path string) (release func()) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(200)")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(context.Background(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("her log's file could not be held: %v", err)
	}
	done := false
	release = func() {
		if !done {
			done = true
			conn.ExecContext(context.Background(), "ROLLBACK")
			conn.Close()
			db.Close()
		}
	}
	t.Cleanup(release)
	return release
}

// lastSettings: her settings as her log has them last, which is what her next start reads (loadSettings).
func lastSettings(t *testing.T, k *Core) (last Settings, rows int) {
	t.Helper()
	k.Log.Replay(context.Background(), func(e nlog.Event) error {
		var st Settings
		if json.Unmarshal(e.Data, &st) == nil {
			last, rows = st, rows+1
		}
		return nil
	}, "settings")
	return last, rows
}

// HER SETTINGS ARE WHAT HER LOG HAS LAST (IVX VAL-IT34: "Last committed value remains"). Do not disturb is on and
// written. Then her log's file is held and the switch is set OFF: the row cannot be written. The answer is an error
// that says so, the switch in her mind and on her screens is still on, and her rules still read quiet. With the file
// free again ANOTHER setting is changed: its row carries do not disturb ON, so the write that failed did not come
// in with it, and her next start has it on. (Before 25 December 2026 the failed write was answered as done, stayed
// in her mind, and went into the next setting's row.) CONTROL: with the file free the same switch is taken.
func TestASettingThatCannotBeWrittenIsNotKept(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil || r.k.World == nil {
		t.Skip("no ontology")
	}
	if err := r.k.DNDFrom(true, "settings"); err != nil {
		t.Fatal(err)
	}
	if last, rows := lastSettings(t, r.k); !last.DND || rows != 1 || !r.k.quietNow() {
		t.Fatalf("CONTROL: do not disturb on: her log's last %v (%d rows), quiet %v", last.DND, rows, r.k.quietNow())
	}

	release := holdLog(t, r.log)
	err := r.k.DNDFrom(false, "settings")
	release()
	if err == nil || !strings.Contains(err.Error(), "could not be saved") {
		t.Errorf("a switch whose row cannot be written was answered: %v", err)
	}
	if on := r.k.dndView()["on"]; on != true {
		t.Errorf("the switch in her mind after the write that failed: %v, want the last one written (on)", on)
	}
	r.k.dndSync(false) // her next beat
	if !r.k.quietNow() {
		t.Error("her rules read no quiet after the write that failed: the last one written was on")
	}
	if last, rows := lastSettings(t, r.k); !last.DND || rows != 1 {
		t.Fatalf("her log after the write that failed: do not disturb %v, %d rows", last.DND, rows)
	}

	// another setting, written: it does not carry the failed one
	if done, err := r.k.Action("dnd_spans", `[{"name":"Night","from":"22:00","to":"07:00"}]`); !done || err != nil {
		t.Fatal(done, err)
	}
	if last, rows := lastSettings(t, r.k); !last.DND || rows != 2 || len(last.DNDSpans) != 1 {
		t.Errorf("the next setting's row: do not disturb %v, %d times of day, %d rows; want on, 1, 2", last.DND, len(last.DNDSpans), rows)
	}

	// CONTROL: the file free, the same switch is taken, written, and her rules read it
	if err := r.k.DNDFrom(false, "settings"); err != nil {
		t.Fatal(err)
	}
	if last, rows := lastSettings(t, r.k); last.DND || rows != 3 || r.k.dndView()["on"] != false {
		t.Errorf("CONTROL: the switch off with her log free: her log's last %v (%d rows), in her mind %v", last.DND, rows, r.k.dndView()["on"])
	}
}

// A SETTING OF ANOTHER KIND THAT CANNOT BE WRITTEN is not kept either (her settings' other road, Action): her
// do-not-disturb times of day are those written last.
func TestATimeOfDayThatCannotBeWrittenIsNotKept(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil || r.k.World == nil {
		t.Skip("no ontology")
	}
	release := holdLog(t, r.log)
	done, err := r.k.Action("dnd_spans", `[{"name":"Night","from":"22:00","to":"07:00"}]`)
	release()
	if !done || err == nil || !strings.Contains(err.Error(), "could not be saved") {
		t.Errorf("times of day whose row cannot be written were answered: %v %v", done, err)
	}
	if spans := r.k.dndView()["spans"].([]DNDSpan); len(spans) != 0 {
		t.Errorf("her times of day after the write that failed: %v, want none", spans)
	}
	if _, rows := lastSettings(t, r.k); rows != 0 {
		t.Errorf("her log has %d rows of settings after a write that failed", rows)
	}
}

// THE QUIET IS TOLD WHEN THE WORLD HAS ANSWERED. The switch is on in her mind (a source changed it) and her log's
// file is held, so the world cannot take the word: the tell fails. With the file free again her NEXT BEAT tells it,
// and her rules read quiet. (Before 25 December 2026 the failed tell was marked as told: the switch said on and
// her rules read no quiet until somebody turned it off and on again.)
func TestAQuietTheWorldDidNotTakeIsToldAgain(t *testing.T) {
	r := newRig(t, tasks.All)
	if r.k.gate == nil || r.k.World == nil {
		t.Skip("no ontology")
	}
	r.k.dndSync(false) // her first beat: nothing asked
	if r.k.quietNow() {
		t.Fatal("CONTROL: quiet before anything asked it")
	}
	r.k.mu.Lock()
	r.k.settings.DND = true
	r.k.mu.Unlock()
	release := holdLog(t, r.log)
	err := r.k.dndSync(false)
	release()
	if err == nil {
		t.Skip("the world took the word with her log's file held: this rig's world writes elsewhere, nothing failed")
	}
	if r.k.quietNow() {
		t.Fatal("CONTROL: the tell failed and her rules read quiet all the same")
	}
	if err := r.k.dndSync(false); err != nil { // her next beat
		t.Fatal(err)
	}
	if !r.k.quietNow() {
		t.Error("a tell that failed was not told again at her next beat: the switch is on and her rules read no quiet")
	}
}
