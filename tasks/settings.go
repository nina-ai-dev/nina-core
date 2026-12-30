package tasks

import (
	"os"
	"strings"
	"time"
)

// Settings is a host's tasks: block, as her config has it (Nina Live's app read it on its own until 30 Dec 2026; the
// car takes the same, s-c1be9513 step C): one reading of it for every host, so that what a key means is the same
// everywhere. A host still decides what it does with Escalate and Typed: they are not the runner's.
type Settings struct {
	Enabled   bool          `yaml:"enabled"`
	Provider  string        `yaml:"provider"`
	Model     string        `yaml:"model"`
	Key       string        `yaml:"key"`
	Charter   string        `yaml:"charter"` // a file whose text replaces the host's charter (unreadable: the host's)
	MaxTurns  int           `yaml:"max_turns"`
	MaxTokens int           `yaml:"max_tokens"` // a run's tokens (Config.MaxTokens; 0: no bound)
	Timeout   time.Duration `yaml:"timeout"`
	Transform *bool         `yaml:"transform"`
	Steer     *bool         `yaml:"steer"`
	FollowUp  *bool         `yaml:"follow_up"`
	// Typed: her panel takes a goal straight to her task runner, as a person's request past her voice: a harness's or
	// a benchmark's, never a house's or a car's
	Typed bool `yaml:"typed"`
	// Trace: each request of her tasks and its answer logged whole: a harness's or a benchmark's, never a house's or a
	// car's (the log would keep her every request)
	Trace bool `yaml:"trace"`
	// her memory before each request (default on)
	Recall *bool `yaml:"recall"`
	// an answer accountable to what its calls did (Mechanisms.Account; default on)
	Account *bool `yaml:"account"`
	// a goal goes through the escalate package's rules (default on); false: the voice's own delegate tool
	Escalate *bool `yaml:"escalate"`
	Fallback []struct {
		Provider string `yaml:"provider"`
		Model    string `yaml:"model"`
		Key      string `yaml:"key"`
	} `yaml:"fallback"` // the one-shot asks' next models when the first fails
	// how much her models think before answering (low, medium, high; default low)
	Thinking string `yaml:"thinking"`
}

// On is a switch of Settings: unset is on.
func On(b *bool) bool { return b == nil || *b }

// System is her task model's system prompt: who it works for, the place, the task runner's charter, the skills
// (never her character: her voice says the answer in her own words).
func System(charter, place, skills string) string {
	var b strings.Builder
	b.WriteString("You work for her voice: the person talks with her, and she says your answer in her own words.\n")
	if place = strings.TrimSpace(place); place != "" {
		b.WriteString(place + "\n")
	}
	b.WriteString("\n" + strings.TrimSpace(charter) + "\n")
	if skills = strings.TrimSpace(skills); skills != "" {
		b.WriteString("\n# Your skills\n\nWhat her plugins teach you about their tools.\n\n" + skills + "\n")
	}
	return b.String()
}

// Config is s as her task runner's Config: the system prompt made of charter (the host's own, or the file s names),
// place and skills; health, where her models' health is written. expand turns a configured path into a file's (nil:
// as written). The host adds its own after: Gate, Strain, Emit and the like.
func (s Settings) Config(charter, place, skills, health string, expand func(string) string) *Config {
	if expand == nil {
		expand = func(p string) string { return p }
	}
	if s.Charter != "" {
		if b, err := os.ReadFile(expand(s.Charter)); err == nil {
			charter = string(b)
		}
	}
	var fbs []Fallback
	for _, f := range s.Fallback {
		fbs = append(fbs, Fallback{Provider: f.Provider, Model: f.Model, KeyFile: expand(f.Key)})
	}
	return &Config{Provider: s.Provider, Model: s.Model, KeyFile: s.Key, System: System(charter, place, skills), Fallbacks: fbs,
		MaxTurns: s.MaxTurns, MaxTokens: s.MaxTokens, Timeout: s.Timeout, Thinking: s.Thinking, Trace: s.Trace, Health: health,
		Mech: Mechanisms{Transform: On(s.Transform), Steer: On(s.Steer), FollowUp: On(s.FollowUp), Recall: On(s.Recall), Account: On(s.Account)}}
}
