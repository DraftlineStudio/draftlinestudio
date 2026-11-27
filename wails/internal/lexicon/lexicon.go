// Package lexicon derives the book's spell-exemption word list from the story bible, resolved entities, and the fact ledger.
package lexicon

import (
	"strings"

	"draftline/internal/types"
)

// BookWords returns the display-cased names the spell check should accept for
// this book, deduplicated case-insensitively in insertion order: recall-first,
// so a detected name counts until it is rejected while aliases stay
// confirmation-gated because automatic alias lists hold suspected misspellings.
func BookWords(book *types.BookData) []string {
	if book == nil {
		return nil
	}
	var words []string
	seen := make(map[string]struct{})
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		words = append(words, name)
	}

	for _, character := range book.StoryBible.Characters {
		if character.IsAutoDetected && character.DetectionStatus == "rejected" {
			continue
		}
		add(character.Name)
		confirmed := !character.IsAutoDetected || character.DetectionStatus == "accepted"
		if !confirmed {
			continue
		}
		aliases := character.Aliases
		if character.IsAutoDetected {
			aliases = character.SpellingAliases
		}
		for _, alias := range aliases {
			add(alias)
		}
	}

	if resolution := book.Analysis.EntityResolution; resolution != nil {
		for _, entity := range resolution.Entities {
			if entity.CharacterID != "" || entity.DetectionStatus == "rejected" {
				continue
			}
			add(entity.Canonical)
			if entity.DetectionStatus != "accepted" {
				continue
			}
			for _, alias := range entity.Aliases {
				add(alias)
			}
		}
	}

	if plotwalk := book.Analysis.Plotwalk; plotwalk != nil {
		for _, fact := range plotwalk.Facts {
			switch fact.Type {
			case "entity.alias":
				add(fact.Object)
			case "setting.location":
				for _, name := range fact.SubjectNames {
					add(name)
				}
			}
		}
	}

	return words
}
