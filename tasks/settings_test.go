package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// A host's tasks: block read once for every host (Nina Live's app and the car's core, s-c1be9513 step C): the keys as
// her configs have them, the mechanisms on unless a key says false, the charter file in place of the host's, a
// fallback's key file expanded and the main key as written, and the system prompt as Live's app made it. CONTROLs:
// an unreadable charter file keeps the host's; a mechanism set false is off.
func TestATasksBlockIsReadTheSameForEveryHost(t *testing.T) {
	dir := t.TempDir()
	charterFile := filepath.Join(dir, "charter.md")
	if err := os.WriteFile(charterFile, []byte("The car's own charter."), 0o600); err != nil {
		t.Fatal(err)
	}
	var s Settings
	block := "enabled: true\nprovider: ollama\nmodel: gpt-oss:20b\nkey: /keys/tasks.key\nmax_turns: 8\nmax_tokens: 60000\ntimeout: 60s\n" +
		"steer: false\nthinking: low\ncharter: " + charterFile + "\nfallback:\n  - {provider: google, model: gemini-3.5-flash, key: ~/fb.key}\n"
	if err := yaml.Unmarshal([]byte(block), &s); err != nil {
		t.Fatal(err)
	}
	expand := func(p string) string { return strings.Replace(p, "~/", "/home/someone/", 1) }
	c := s.Config("The host's charter.", "You are in a car.", "- radio: plays stations", filepath.Join(dir, "task-models.json"), expand)
	if !s.Enabled || c.Provider != "ollama" || c.Model != "gpt-oss:20b" || c.KeyFile != "/keys/tasks.key" || c.MaxTurns != 8 || c.MaxTokens != 60000 ||
		c.Timeout != 60*time.Second || c.Thinking != "low" || c.Trace || c.Health != filepath.Join(dir, "task-models.json") {
		t.Fatalf("the block: %+v", c)
	}
	if m := c.Mech; !m.Transform || m.Steer || !m.FollowUp || !m.Recall || !m.Account {
		t.Fatalf("the mechanisms: %+v (steer set false, the rest unset: on)", m)
	}
	if len(c.Fallbacks) != 1 || c.Fallbacks[0].KeyFile != "/home/someone/fb.key" || c.Fallbacks[0].Model != "gemini-3.5-flash" {
		t.Fatalf("the fallback: %+v", c.Fallbacks)
	}
	want := "You work for her voice: the person talks with her, and she says your answer in her own words.\nYou are in a car.\n" +
		"\nThe car's own charter.\n\n# Your skills\n\nWhat her plugins teach you about their tools.\n\n- radio: plays stations\n"
	if c.System != want {
		t.Fatalf("the system prompt:\n%q\nwant\n%q", c.System, want)
	}
	// CONTROL: a charter file that cannot be read keeps the host's charter
	s.Charter = filepath.Join(dir, "none.md")
	if c := s.Config("The host's charter.", "", "", "", nil); !strings.Contains(c.System, "The host's charter.") || strings.Contains(c.System, "# Your skills") {
		t.Fatalf("an unreadable charter, no skills: %q", c.System)
	}
	// CONTROL: nothing set: every mechanism on, as Live's default
	if m := (Settings{}).Config("x", "", "", "", nil).Mech; m != All {
		t.Fatalf("unset: %+v, want all on", m)
	}
}
