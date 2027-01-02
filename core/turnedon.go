package core

import (
	"fmt"
	"strings"

	"github.com/metis-lang-dev/metis-runtime/pkg/ontolink"
)

// A rule that turns a deed away speaks of the class ("I cannot open the door from here"), and the person asked for one
// thing of it by its name: the hood. So where the request names its thing (the frame's device, a plugin's thing:), her
// voice gets that name with the rule's sentence, and says it of the thing they asked for.

// turnedOn: a deed turned away by the rule whose sentence this is. thing: what it was asked of ("": nothing named it); one
// that the sentence names already is not said twice.
func turnedOn(thing, sentence string) string {
	if thing = strings.TrimSpace(thing); thing == "" || names(sentence, thing) {
		return "Not done: " + sentence
	}
	return fmt.Sprintf("Not done, for %q: %s (That is the rule for all of its kind: say it of %q, as they did.)", thing, sentence, thing)
}

// names: does the sentence say that thing's name, as words?
func names(sentence, thing string) bool {
	plain := func(s string) string {
		return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" .,;:!?\"()", r) }), " ") + " "
	}
	return strings.Contains(plain(sentence), plain(thing))
}

// packageWordsOn: packageWords, for a call on that thing.
func packageWordsOn(thing, name, verb string, o ontolink.Outcome, said string, err error) (status, text string) {
	if err == nil && o.Status == "declined" && o.Reason == "not_allowed" && o.Said != "" {
		return "refused", turnedOn(thing, o.Said) + " Say so; do not try another way."
	}
	return packageWords(name, verb, o, said, err)
}
