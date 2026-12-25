package core

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	nlog "github.com/nina-ai-dev/nina-core/log"
	"github.com/nina-ai-dev/nina-core/tasks"
)

// chainCore: her core with a task runner that has one provider's key (google), on a log of its own; again: her next
// start on the same log (her settings read from it).
func chainCore(t *testing.T) (k *Core, again func() *Core) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nina.db")
	key := filepath.Join(t.TempDir(), "key")
	os.WriteFile(key, []byte("x"), 0o600)
	start := func() *Core {
		L, err := nlog.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { L.Close() })
		r, err := tasks.New(tasks.Config{Provider: "google", Model: "gemini-4-hydrogen", KeyFile: key, System: "test"})
		if err != nil {
			t.Fatal(err)
		}
		k := &Core{Log: L, Tasks: r, Cfg: Config{Log: L, Now: func() float64 { return 1 }}}
		k.voice = &screensVoice{}
		k.loadSettings(context.Background())
		return k
	}
	return start(), start
}

func (k *Core) settingsInMind() Settings { k.mu.Lock(); defer k.mu.Unlock(); return k.settings }

// A CHAIN OF TASK MODELS HER RUNNER REFUSES IS NOT KEPT (the same shape as a setting that cannot be written,
// settings_kept_test.go; ivx-controller, s-fd30baf8, 25 December 2026: "THE SAME SHAPE on the task models' road:
// yes, mend it too"). The person sets a model of a provider she has no key for: the answer is the error, no row is
// written, AND her mind does not keep it: the next setting's row does not carry the refused chain into her log.
// (Before: it stayed in her mind, went into the next setting's row, and from her next start every setting was
// answered with its error.) CONTROL: a model she has a key for is taken, written, and in use.
func TestAChainHerRunnerRefusesIsNotKept(t *testing.T) {
	k, again := chainCore(t)
	if done, err := k.Action("task_models", "openrouter/no-key-for-this"); !done || err == nil {
		t.Fatalf("a model of a provider with no key was taken: %v %v", done, err)
	}
	if got := k.settingsInMind().TaskModels; len(got) != 0 {
		t.Errorf("the refused chain is in her mind: %v", got)
	}
	if _, rows := lastSettings(t, k); rows != 0 {
		t.Errorf("the refused chain was written: %d rows", rows)
	}
	if done, err := k.Action("name", "Vera"); !done || err != nil {
		t.Fatalf("the next setting, her name: %v %v", done, err)
	}
	if last, rows := lastSettings(t, k); rows != 1 || last.Name != "Vera" || len(last.TaskModels) != 0 {
		t.Errorf("the next setting's row: name %q, task models %v, %d rows; want Vera, none, 1", last.Name, last.TaskModels, rows)
	}
	if k2 := again(); k2.settingsInMind().Name != "Vera" || len(k2.settingsInMind().TaskModels) != 0 {
		t.Errorf("after her next start: %+v", k2.settingsInMind())
	}

	// CONTROL: a model she has a key for
	if done, err := k.Action("task_models", "google/gemini-4-helium"); !done || err != nil {
		t.Fatalf("CONTROL: a model of a provider she has a key for: %v %v", done, err)
	}
	_, active := k.Tasks.Models()
	if last, rows := lastSettings(t, k); rows != 2 || !slices.Equal(last.TaskModels, []string{"google/gemini-4-helium"}) || !slices.Equal(active, []string{"google/gemini-4-helium"}) {
		t.Errorf("CONTROL: her log's last %v (%d rows), in use %v", last.TaskModels, rows, active)
	}
}

// A CHAIN THAT WAS GOOD WHEN IT WAS SAVED AND IS REFUSED NOW DOES NOT REFUSE HER OTHER SETTINGS. Her log has a
// chain with a model of a provider whose key has been taken away since. At her start that is forgiven (her
// config's model is used, her name is kept). And it is forgiven afterwards: the person changes her name: taken,
// written, there after her next start, her config's model still in use. (Before 25 December 2026 every setting from
// then on was answered with the chain's error and not written: it worked until her next start and was lost.)
// Only what changes the models is refused by them: another model with no key is refused and the saved chain stays
// as it was; the chain emptied (her config's) is taken, and then nothing is stale any more.
func TestAChainGoneStaleDoesNotRefuseHerOtherSettings(t *testing.T) {
	k, again := chainCore(t)
	if _, err := k.Log.Append(1, "settings", "set", "task_models", "", Settings{Name: "Old", TaskModels: []string{"openrouter/its-key-is-gone"}}, 1); err != nil {
		t.Fatal(err)
	}
	k = again()
	_, active := k.Tasks.Models()
	configs := []string{"google/gemini-4-hydrogen"} // her config's model: what is in use when no chain of the person's is
	if k.settingsInMind().Name != "Old" || !slices.Equal(active, configs) {
		t.Fatalf("at her start with a stale chain: her name %q, the chain in use %v (want Old, and her config's %v)", k.settingsInMind().Name, active, configs)
	}
	if done, err := k.Action("name", "Vera"); !done || err != nil {
		t.Fatalf("her name changed while the saved chain is stale: %v %v", done, err)
	}
	if last, rows := lastSettings(t, k); rows != 2 || last.Name != "Vera" {
		t.Errorf("her log's last: name %q, %d rows; want Vera, 2", last.Name, rows)
	}
	if k2 := again(); k2.settingsInMind().Name != "Vera" {
		t.Errorf("after her next start her name is %q", k2.settingsInMind().Name)
	}
	if _, active := k.Tasks.Models(); !slices.Equal(active, configs) {
		t.Errorf("the chain in use after another setting was kept: %v, want her config's %v", active, configs)
	}

	// what changes the models is still refused by them, and the settings before it stay
	if done, err := k.Action("task_models", "openrouter/another-without-key"); !done || err == nil {
		t.Fatalf("another model with no key was taken: %v %v", done, err)
	}
	if st := k.settingsInMind(); !slices.Equal(st.TaskModels, []string{"openrouter/its-key-is-gone"}) || st.Name != "Vera" {
		t.Errorf("after the refused change: %+v", st)
	}
	if _, rows := lastSettings(t, k); rows != 2 {
		t.Errorf("the refused change was written: %d rows", rows)
	}
	// the chain emptied: her config's, and nothing is stale
	if done, err := k.Action("task_models", ""); !done || err != nil {
		t.Fatalf("the chain emptied: %v %v", done, err)
	}
	if done, err := k.Action("task_thinking", "high"); !done || err != nil {
		t.Fatalf("the thinking level after it: %v %v", done, err)
	}
	if last, rows := lastSettings(t, k); rows != 4 || len(last.TaskModels) != 0 || last.TaskThinking != "high" || last.Name != "Vera" {
		t.Errorf("her log's last: %+v (%d rows)", last, rows)
	}
}
