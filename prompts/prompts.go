// Package prompts gives her hosts the parts of her voice's protocol (voice.md) that are the same wherever she runs.
// Nina Live reads the whole file from its data (seam.Data) and fills its slots; a host with a charter of its own (the
// car) takes a part from here, so that the words her dialogue gate's arguments are explained with have one source.
package prompts

import (
	_ "embed"
	"strings"
)

//go:embed voice.md
var voice string

// Acts: what every call that asks for something carries (act, said_to, evidence, also), as voice.md says it: from its
// line "Acts:" to the line on calls written inside arguments. "" when voice.md has no such part any more: its test
// says so before a host finds out.
func Acts() string {
	const first, last = "Acts:", "These belong to the call you make"
	var out []string
	for _, line := range strings.Split(voice, "\n") {
		switch {
		case len(out) == 0 && !strings.HasPrefix(line, first):
			continue
		case strings.HasPrefix(line, last):
			return strings.Join(append(out, line), "\n")
		}
		out = append(out, line)
	}
	return ""
}
