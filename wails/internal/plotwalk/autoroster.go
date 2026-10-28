package plotwalk

import (
	"sort"
	"strings"
	"unicode"

	"draftline/internal/dialogue"
	"draftline/internal/entityresolution"
)

// GuessRoster builds a conservative stand-in cast for text that has no story
// bible (the diagnostic CLI): runs of capitalized words seen at least twice,
// at least once away from a sentence start, whose lowercase form never
// appears as an ordinary word. Honorifics prefix a name without becoming
// one.
func GuessRoster(text string) []dialogue.RosterEntry {
	sentenceStarts := map[int]bool{}
	for _, sent := range dialogue.AttributeChapter(text, nil) {
		tokens := tokenizeWords(sent.Text)
		if len(tokens) > 0 {
			sentenceStarts[sent.Start+tokens[0].start] = true
		}
	}

	lowercase := map[string]bool{}
	tokens := tokenizeWords(text)
	for _, token := range tokens {
		if first, _ := firstRune(token.word); unicode.IsLower(first) {
			lowercase[token.lower] = true
		}
	}

	type candidate struct {
		count      int
		midwise    bool // seen somewhere other than a sentence start
		firstStart int
	}
	candidates := map[string]*candidate{}

	for t := 0; t < len(tokens); t++ {
		token := tokens[t]
		if !isNameToken(token) || entityresolution.DefaultHonorifics[token.lower] {
			continue
		}
		// Extend across adjacent capitalized tokens: "Ebenezer Chungus".
		end := t
		for end+1 < len(tokens) && isNameToken(tokens[end+1]) &&
			!entityresolution.DefaultHonorifics[tokens[end+1].lower] &&
			gapIsSpace(text, tokens[end].end, tokens[end+1].start) {
			end++
		}
		name := text[token.start:tokens[end].end]
		entry := candidates[name]
		if entry == nil {
			entry = &candidate{firstStart: token.start}
			candidates[name] = entry
		}
		entry.count++
		if !sentenceStarts[token.start] {
			entry.midwise = true
		}
		t = end
	}

	var names []string
	for name, entry := range candidates {
		if entry.count < 2 || !entry.midwise {
			continue
		}
		single := !strings.Contains(name, " ")
		if single && lowercase[strings.ToLower(name)] {
			continue
		}
		names = append(names, name)
	}
	sort.Slice(names, func(a, b int) bool {
		return candidates[names[a]].firstStart < candidates[names[b]].firstStart
	})

	// A single token already covered by a multi-token name becomes its
	// alias, not its own character.
	var roster []dialogue.RosterEntry
	for _, name := range names {
		if !strings.Contains(name, " ") && aliasOf(roster, name) {
			continue
		}
		entry := dialogue.RosterEntry{Key: strings.ToLower(name), Name: name}
		for _, part := range strings.Fields(name) {
			if part != name {
				entry.Aliases = append(entry.Aliases, part)
			}
		}
		roster = append(roster, entry)
	}
	return roster
}

func aliasOf(roster []dialogue.RosterEntry, name string) bool {
	for i := range roster {
		for _, part := range strings.Fields(roster[i].Name) {
			if part == name {
				return true
			}
		}
	}
	return false
}

func isNameToken(token wordToken) bool {
	runes := []rune(token.word)
	if len(runes) < 2 {
		return false
	}
	if !unicode.IsUpper(runes[0]) {
		return false
	}
	for _, r := range runes[1:] {
		if unicode.IsUpper(r) {
			return false // all-caps and camel-case are not names
		}
	}
	return true
}

func gapIsSpace(text string, from, to int) bool {
	return strings.TrimSpace(text[from:to]) == "" && to-from <= 2
}

func firstRune(word string) (rune, int) {
	for _, r := range word {
		return r, 1
	}
	return 0, 0
}
