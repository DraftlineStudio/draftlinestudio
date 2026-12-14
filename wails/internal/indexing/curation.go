package indexing

import (
	"fmt"
	"strings"

	"draftline/internal/types"
)

// rebuildCharactersFromEntities refreshes detected characters while keeping every author-written profile.
func rebuildCharactersFromEntities(book *types.BookData) {
	ed := book.Analysis.EntityResolution

	rebuilt := make([]types.Character, 0)
	var previous []types.Character
	manualNames := map[string]bool{}
	for _, char := range book.StoryBible.Characters {
		if char.IsAutoDetected {
			previous = append(previous, char)
			continue
		}
		rebuilt = append(rebuilt, char)
		manualNames[normalizedName(char.Name)] = true
	}

	restoreProfiledEntities(ed.Entities, previous)
	detected := make([]types.Character, 0, len(ed.Entities))
	for _, char := range ConvertEntitiesToCharacters(recordsToEntities(ed.Entities), recordsToMentions(ed.Mentions)) {
		if !manualNames[normalizedName(char.Name)] {
			detected = append(detected, char)
		}
	}

	owners := matchPreviousCharacters(previous, detected)
	usedIDs := map[string]bool{}
	liveNames := map[string]bool{}
	for _, char := range append(append([]types.Character{}, rebuilt...), detected...) {
		usedIDs[char.ID] = true
		for name := range characterNames(char) {
			liveNames[name] = true
		}
	}

	newIDs := map[string]string{}
	var unplaced []types.Character
	for i, old := range previous {
		if owner := owners[i]; owner != -1 {
			newIDs[old.ID] = detected[owner].ID
			continue
		}
		if !hasProfile(old) {
			continue
		}
		kept := withoutDetection(old, liveNames, usedIDs)
		newIDs[old.ID] = kept.ID
		unplaced = append(unplaced, kept)
	}

	book.StoryBible.Characters = append(append(rebuilt, detected...), unplaced...)
	remapNarrators(&book.StoryBible, newIDs)
}

// matchPreviousCharacters pairs each earlier character with its current detection, or -1, and copies its profile over.
func matchPreviousCharacters(previous, detected []types.Character) []int {
	owners := make([]int, len(previous))
	claimed := make([]bool, len(detected))
	byName := map[string]int{}
	names := make([]map[string]bool, len(detected))
	for i, char := range detected {
		byName[normalizedName(char.Name)] = i
		names[i] = characterNames(char)
	}
	claim := func(old, owner int) {
		owners[old] = owner
		claimed[owner] = true
		adoptProfile(&detected[owner], previous[old])
	}

	for i, old := range previous {
		owners[i] = -1
		if owner, ok := byName[normalizedName(old.Name)]; ok {
			claim(i, owner)
		}
	}

	// A former display name held as an alias by one character identifies that character.
	for i, old := range previous {
		if owners[i] != -1 {
			continue
		}
		owner, holders, name := -1, 0, normalizedName(old.Name)
		for j := range detected {
			if names[j][name] {
				owner = j
				holders++
			}
		}
		if holders == 1 {
			claim(i, owner)
		}
	}

	// Shared aliases alone are weak evidence, so they only reach characters nobody else matched.
	for _, profiledPass := range []bool{true, false} {
		for i, old := range previous {
			if owners[i] != -1 || hasProfile(old) != profiledPass {
				continue
			}
			oldNames := characterNames(old)
			owner, best, tied := -1, 0, false
			for j, char := range detected {
				if claimed[j] {
					continue
				}
				score := 0
				for name := range names[j] {
					if oldNames[name] {
						score++
					}
				}
				if oldNames[normalizedName(char.Name)] {
					score += len(oldNames)
				}
				if score > best {
					owner, best, tied = j, score, false
				} else if score == best {
					tied = true
				}
			}
			if owner != -1 && !tied {
				claim(i, owner)
			}
		}
	}
	return owners
}

// hasProfile reports whether the author has written anything on a detected character.
func hasProfile(char types.Character) bool {
	if char.Role != "" && char.Role != "minor" {
		return true
	}
	for _, text := range []string{char.Description, char.Appearance, char.Personality, char.Motivation, char.Notes} {
		if strings.TrimSpace(text) != "" {
			return true
		}
	}
	return false
}

// adoptProfile copies author fields onto a detected character, joining text when both already have some.
func adoptProfile(char *types.Character, old types.Character) {
	if old.Role != "" && (char.Role == "" || char.Role == "minor") {
		char.Role = old.Role
	}
	char.Description = joinProfileText(char.Description, old.Description)
	char.Appearance = joinProfileText(char.Appearance, old.Appearance)
	char.Personality = joinProfileText(char.Personality, old.Personality)
	char.Motivation = joinProfileText(char.Motivation, old.Motivation)
	char.Notes = joinProfileText(char.Notes, old.Notes)
}

func joinProfileText(current, added string) string {
	if strings.TrimSpace(added) == "" || current == added {
		return current
	}
	if strings.TrimSpace(current) == "" {
		return added
	}
	return current + "\n\n" + added
}

// withoutDetection keeps a profile whose character was not detected, clearing data that now belongs to others.
func withoutDetection(char types.Character, liveNames, usedIDs map[string]bool) types.Character {
	char.Aliases = namesNotIn(char.Aliases, liveNames)
	char.SpellingAliases = namesNotIn(char.SpellingAliases, liveNames)
	char.MentionCount = 0
	char.FirstChapter = 0
	char.ChapterMentions = nil

	base := "profile-" + strings.TrimPrefix(char.ID, "profile-")
	char.ID = base
	for n := 2; usedIDs[char.ID]; n++ {
		char.ID = fmt.Sprintf("%s-%d", base, n)
	}
	usedIDs[char.ID] = true
	return char
}

// restoreProfiledEntities readmits rejected entities whose character the author still keeps a profile for.
func restoreProfiledEntities(entities []types.EntityRecord, previous []types.Character) {
	statuses := map[string]string{}
	for _, char := range previous {
		if hasProfile(char) {
			statuses[normalizedName(char.Name)] = char.DetectionStatus
		}
	}
	for i := range entities {
		status, ok := statuses[normalizedName(entities[i].Canonical)]
		if !ok || entities[i].DetectionStatus != "rejected" {
			continue
		}
		if status == "" || status == "rejected" {
			status = "review"
		}
		entities[i].DetectionStatus = status
	}
}

// remapNarrators follows narrator assignments to the IDs their characters now have.
func remapNarrators(bible *types.StoryBible, newIDs map[string]string) {
	if id, ok := newIDs[bible.NarratorCharacterID]; ok {
		bible.NarratorCharacterID = id
	}
	if len(bible.ChapterNarrators) == 0 {
		return
	}
	narrators := make(map[string]string, len(bible.ChapterNarrators))
	for chapter, id := range bible.ChapterNarrators {
		if next, ok := newIDs[id]; ok {
			id = next
		}
		narrators[chapter] = id
	}
	bible.ChapterNarrators = narrators
}

func normalizedName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func characterNames(char types.Character) map[string]bool {
	return normalizedNameSet(append([]string{char.Name}, char.Aliases...))
}

func namesNotIn(names []string, taken map[string]bool) []string {
	free := []string{}
	for _, name := range names {
		if !taken[normalizedName(name)] {
			free = append(free, name)
		}
	}
	return free
}
