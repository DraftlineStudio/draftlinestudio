package indexing

import (
	"fmt"

	"draftline/internal/dialogue"
	"draftline/internal/plotwalk"
	"draftline/internal/types"
)

// First-person narration never names its narrator, so name-based mention
// extraction cannot see them: a first-person protagonist gets no scene
// membership, no mention counts, and no relationships. Once the writer has
// assigned a narrator (story bible), narration's first-person pronouns
// become mentions of that character — one per sentence, never inside quotes,
// where "I" belongs to the speaker.

func synthesizeNarratorMentions(book *types.BookData, chapterTexts []string) {
	if book.StoryBible.NarratorCharacterID == "" && len(book.StoryBible.ChapterNarrators) == 0 {
		return
	}
	data := book.Analysis.EntityResolution
	entityIdxByCharacter := map[string]int{}
	for idx := range data.Entities {
		if cid := data.Entities[idx].CharacterID; cid != "" {
			entityIdxByCharacter[cid] = idx
		}
	}
	characterByID := map[string]types.Character{}
	for _, character := range book.StoryBible.Characters {
		characterByID[character.ID] = character
	}
	// A never-named narrator has no detected entity; they get one, so the
	// codex has a card to hang the mentions and relationships on.
	ensureEntity := func(characterID string) int {
		if idx, ok := entityIdxByCharacter[characterID]; ok {
			return idx
		}
		character, ok := characterByID[characterID]
		if !ok || character.Name == "" {
			return -1
		}
		data.Entities = append(data.Entities, types.EntityRecord{
			ID:              "entity-narrator-" + characterID,
			Canonical:       character.Name,
			Kind:            "person",
			DetectionStatus: "accepted",
			Confidence:      1,
			CharacterID:     characterID,
		})
		entityIdxByCharacter[characterID] = len(data.Entities) - 1
		return len(data.Entities) - 1
	}

	chapters := AllChapters(book)
	for chapterIdx, text := range chapterTexts {
		if text == "" || chapterIdx >= len(chapters) {
			continue
		}
		characterID := narratorCharacterID(book, chapters[chapterIdx].ID)
		if characterID == "" {
			continue
		}
		entityIdx := ensureEntity(characterID)
		if entityIdx < 0 {
			continue
		}
		for sentIdx, sent := range dialogue.AttributeChapter(text, nil) {
			span := firstNarrationPronoun(sent)
			if span == nil {
				continue
			}
			id := fmt.Sprintf("pov-%d-%d", chapterIdx, sentIdx)
			data.Mentions = append(data.Mentions, types.MentionRecord{
				ID:         id,
				Text:       text[span[0]:span[1]],
				Chapter:    chapterIdx,
				CharOffset: span[0],
			})
			data.Entities[entityIdx].MentionIDs = append(data.Entities[entityIdx].MentionIDs, id)
		}
	}
}

// firstNarrationPronoun finds one first-person pronoun per sentence outside
// its quoted ranges, offsets chapter-absolute.
func firstNarrationPronoun(sent dialogue.SentenceResult) []int {
	for _, match := range plotwalk.FirstPersonPronouns(sent.Text) {
		start, end := sent.Start+match[0], sent.Start+match[1]
		quoted := false
		for _, r := range sent.QuotedRanges {
			if start >= r[0] && end <= r[1] {
				quoted = true
				break
			}
		}
		if !quoted {
			return []int{start, end}
		}
	}
	return nil
}

// narratorCharacterID mirrors plotwalk.NarratorName's resolution, returning
// the character ID instead of the display name.
func narratorCharacterID(book *types.BookData, chapterID string) string {
	id := book.StoryBible.NarratorCharacterID
	if override, ok := book.StoryBible.ChapterNarrators[chapterID]; ok {
		id = override
	}
	return id
}
