package indexing

import (
	"testing"

	"draftline/internal/types"
)

func firstPersonBook() types.BookData {
	book := types.BookData{Body: []types.ChapterItem{{
		ID:    "ch1",
		Title: "Chapter 1",
		Type:  "chapter",
		Content: `<p>I crossed the yard before the bells rang. Mara Ionescu waved at me from the gate.</p>` +
			`<p>“You're late again,” Mara Ionescu said. My boots were soaked through. Mara Ionescu laughed at my boots.</p>`,
	}}}
	book.StoryBible.Characters = []types.Character{{ID: "c-wren", Name: "Wren"}}
	book.StoryBible.NarratorCharacterID = "c-wren"
	return book
}

func TestNarratorMentionsSynthesized(t *testing.T) {
	book := firstPersonBook()
	if result := IndexBook(&book); !result.Success {
		t.Fatalf("IndexBook failed: %s", result.Error)
	}
	var narrator *types.EntityRecord
	for i := range book.Analysis.EntityResolution.Entities {
		if book.Analysis.EntityResolution.Entities[i].CharacterID == "c-wren" {
			narrator = &book.Analysis.EntityResolution.Entities[i]
		}
	}
	if narrator == nil {
		t.Fatalf("no entity for the unnamed narrator: %+v", book.Analysis.EntityResolution.Entities)
	}
	if narrator.Canonical != "Wren" || len(narrator.MentionIDs) < 3 {
		t.Fatalf("narrator mentions missing: %+v", narrator)
	}
	byID := map[string]types.MentionRecord{}
	for _, mention := range book.Analysis.EntityResolution.Mentions {
		byID[mention.ID] = mention
	}
	for _, id := range narrator.MentionIDs {
		if _, ok := byID[id]; !ok {
			t.Fatalf("narrator mention %s not in the mention table", id)
		}
	}
}

func TestNarratorMentionsSkipQuotedFirstPerson(t *testing.T) {
	book := firstPersonBook()
	book.Body[0].Content = `<p>“I am sure of it,” Mara Ionescu said. Mara Ionescu left the yard before the bells rang.</p>`
	if result := IndexBook(&book); !result.Success {
		t.Fatalf("IndexBook failed: %s", result.Error)
	}
	for _, entity := range book.Analysis.EntityResolution.Entities {
		if entity.CharacterID == "c-wren" && len(entity.MentionIDs) != 0 {
			t.Fatalf("quoted first person credited to the narrator: %+v", entity)
		}
	}
}

func TestNoSynthesisWithoutAssignment(t *testing.T) {
	book := firstPersonBook()
	book.StoryBible.NarratorCharacterID = ""
	if result := IndexBook(&book); !result.Success {
		t.Fatalf("IndexBook failed: %s", result.Error)
	}
	for _, mention := range book.Analysis.EntityResolution.Mentions {
		if len(mention.ID) >= 4 && mention.ID[:4] == "pov-" {
			t.Fatalf("mentions synthesized without a narrator assignment: %+v", mention)
		}
	}
}
