package core

import "strings"

// What her rules' narration says to the person when her voice cannot say it (view.Line.Words; unsaid.go): a plain
// sentence or two in her own voice, made of the same parts as the note for her model and never that note itself, which
// instructs a model ("Tell the person in one sentence ..."). No rule's own sentence, no tool's name and no word of her
// rules' bookkeeping (what was asked of them, which atoms) is in them: her host shows them as they are.

// How an idea of hers ends, for the person.
const (
	ideaOnYes      = "I do nothing for it before you say yes"
	ideaNothingCan = "Nothing here can do it"
)

// ideaCannot: she would do it herself and cannot, with the cause in words ("there is no lamp in the hall").
func ideaCannot(cause string) string { return "I cannot do it myself: " + plainWord(cause) }

// shownDeed: a deed in words, "to turn on the light".
func shownDeed(deed, class string) string {
	return "to " + plainWord(deed) + " the " + plainWord(class)
}

// reason: " (why)", or nothing without one.
func reason(why string) string {
	if why = strings.TrimSpace(why); why == "" {
		return ""
	}
	return " (" + why + ")"
}

// shownDone: her rules did something themselves (loopSayDone). why: the reason in words for the person, "" for none.
func shownDone(what, why string) string {
	return "I did something myself" + reason(why) + ": " + what + ". It is easily taken back: say so."
}

// shownIdea: an idea of her rules' that nobody asked for (loopOffer); nothing is done. end: how it stands (ideaOnYes,
// ideaNothingCan, ideaCannot).
func shownIdea(what, why, end string) string {
	return "An idea of mine" + reason(why) + ": " + what + ". " + end + "."
}

// shownNews: what became of something, already in her own words (loopSayNews).
func shownNews(words string) string { return strings.TrimRight(strings.TrimSpace(words), ". ") + "." }

// shownKept: what was kept while she could not tell it, oldest first, as one text; dropped: how many older ones were
// let go. A note kept without words for the person is not in it.
func shownKept(kept []keptNote, dropped int) string {
	var said []string
	for _, n := range kept {
		if s := strings.TrimSpace(n.shown); s != "" {
			said = append(said, s)
		}
	}
	if len(said) == 0 {
		return ""
	}
	out := strings.Join(said, " ")
	if len(kept) > 1 || dropped > 0 {
		out = "Meanwhile: " + out
	}
	if dropped > 0 {
		out += " Older ones were dropped: there were too many."
	}
	return out
}

// wishOfYours: why she did something or has an idea, when it serves what the person wished.
const wishOfYours = "for a wish of yours"

// shownWishAsked: a deed for a wish has had its time and nothing reads what was wished (memberAskRight): she asks.
func shownWishAsked(quality, level, what string) string {
	return "For your wish (" + plainWord(quality) + " " + plainWord(level) + ") I did something: " + what +
		". Nothing here reads the " + plainWord(quality) + ": is it right for you now?"
}

// shownWishActed: her task for a wish ended (pursuitActed): its own answer, or that nothing was done when none of its
// calls went out, whatever its answer says; open: no reading shows it as wished yet, and she asks.
func shownWishActed(quality, level, result string, called, open bool) string {
	out := "My task for the " + plainWord(quality) + " ended: " + strings.TrimRight(strings.TrimSpace(result), ". ") + "."
	if !called {
		out = "My task for the " + plainWord(quality) + " ended with nothing done."
	}
	if open {
		out += " No reading here shows the " + plainWord(quality) + " as " + plainWord(level) + " yet: is it right for you now?"
	}
	return out
}

// shownStock: the pantry runs low on something for what is planned (stockNote's parts); nothing is added unasked.
func shownStock(names, titles []string) string {
	low, planned := stockParts(names, titles)
	return "The pantry runs low on " + low + ", and " + planned + ". I can put it on the shopping list: I add nothing before you say yes."
}

// theyChose: how a choice's answer begins for her model (TakeWhich).
const theyChose = "They chose "

// shownChosen: a choice's answer for the person who made it: what the call made again answered, as it worded it.
func shownChosen(res string) string {
	if rest, ok := strings.CutPrefix(res, theyChose); ok {
		return "You chose " + rest
	}
	return res
}
