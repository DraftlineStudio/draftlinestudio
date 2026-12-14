package indexing

import (
	"strings"
	"testing"

	"draftline/internal/types"
)

func profiled(id, name, notes string, aliases ...string) types.Character {
	return types.Character{
		ID: id, Name: name, Aliases: aliases, IsAutoDetected: true, DetectionStatus: "accepted",
		Role: "protagonist", Description: notes + " description", Notes: notes,
	}
}

func detected(id, name string, aliases ...string) types.EntityRecord {
	return types.EntityRecord{ID: id, Canonical: name, Aliases: aliases, DetectionStatus: "accepted"}
}

func rebuilt(characters []types.Character, entities ...types.EntityRecord) *types.BookData {
	book := &types.BookData{
		StoryBible: types.StoryBible{Characters: characters},
		Analysis:   types.AnalysisData{EntityResolution: &types.EntityData{Entities: entities}},
	}
	rebuildCharactersFromEntities(book)
	return book
}

func characterNamed(t *testing.T, book *types.BookData, name string) types.Character {
	t.Helper()
	for _, character := range book.StoryBible.Characters {
		if character.Name == name {
			return character
		}
	}
	t.Fatalf("no character named %q in %+v", name, book.StoryBible.Characters)
	return types.Character{}
}

func requireProfile(t *testing.T, character types.Character, notes string) {
	t.Helper()
	if character.Role != "protagonist" || character.Notes != notes || character.Description != notes+" description" {
		t.Fatalf("profile was not preserved: %+v", character)
	}
}

func TestRebuildKeepsProfilesWhenCharactersShareAnAlias(t *testing.T) {
	book := rebuilt(
		[]types.Character{
			profiled("entity-1", "Orsa Velk", "first", "Velk", "Orsa"),
			profiled("entity-2", "Dunmar Velk", "second", "Velk"),
			{ID: "entity-3", Name: "Neither Orsa", Aliases: []string{"Neither", "Orsa"}, Role: "minor", IsAutoDetected: true},
		},
		detected("entity-2", "Orsa Velk", "Velk", "Orsa"),
		detected("entity-1", "Dunmar Velk", "Velk"),
		detected("entity-3", "Neither Orsa", "Neither", "Orsa"),
	)
	requireProfile(t, characterNamed(t, book, "Orsa Velk"), "first")
	requireProfile(t, characterNamed(t, book, "Dunmar Velk"), "second")
	if got := characterNamed(t, book, "Neither Orsa"); got.Notes != "" || got.Role != "minor" {
		t.Fatalf("a duplicate borrowed another character's profile: %+v", got)
	}
}

func TestRebuildFollowsARespelledCanonicalName(t *testing.T) {
	book := rebuilt(
		[]types.Character{profiled("entity-1", "Orsa Velck", "first", "Captain Velk")},
		detected("entity-9", "Orsa Velk", "Captain Velk"),
	)
	if len(book.StoryBible.Characters) != 1 {
		t.Fatalf("respelling left a duplicate: %+v", book.StoryBible.Characters)
	}
	requireProfile(t, book.StoryBible.Characters[0], "first")
}

func TestRebuildKeepsAProfileDetectionCannotPlace(t *testing.T) {
	book := rebuilt(
		[]types.Character{profiled("entity-1", "Orsa Velk", "first", "Velk")},
		detected("entity-1", "Dunmar Velk", "Velk"),
		detected("entity-2", "Pell Velk", "Velk"),
	)
	kept := characterNamed(t, book, "Orsa Velk")
	requireProfile(t, kept, "first")
	if kept.ID == "entity-1" || len(kept.Aliases) != 0 || kept.MentionCount != 0 {
		t.Fatalf("kept profile still claims detected data: %+v", kept)
	}

	book.Analysis.EntityResolution.Entities = []types.EntityRecord{detected("entity-1", "Orsa Velk")}
	rebuildCharactersFromEntities(book)
	if len(book.StoryBible.Characters) != 1 {
		t.Fatalf("returning character was duplicated: %+v", book.StoryBible.Characters)
	}
	requireProfile(t, book.StoryBible.Characters[0], "first")
}

func TestMergeKeepsBothProfiles(t *testing.T) {
	book := &types.BookData{
		StoryBible: types.StoryBible{Characters: []types.Character{
			profiled("entity-1", "Orsa Velk", "first", "Orsa"),
			{ID: "entity-2", Name: "Neither Orsa", Role: "minor", Notes: "second", IsAutoDetected: true},
		}},
		Analysis: types.AnalysisData{EntityResolution: &types.EntityData{Entities: []types.EntityRecord{
			detected("entity-1", "Orsa Velk", "Orsa"), detected("entity-2", "Neither Orsa"),
		}}},
	}
	if err := MergeCharacterEntities(book, []string{"entity-1", "entity-2"}, ""); err != nil {
		t.Fatal(err)
	}
	if len(book.StoryBible.Characters) != 1 {
		t.Fatalf("merge left extra characters: %+v", book.StoryBible.Characters)
	}
	got := book.StoryBible.Characters[0]
	if got.Role != "protagonist" || !strings.Contains(got.Notes, "first") || !strings.Contains(got.Notes, "second") {
		t.Fatalf("merge lost profile text: %+v", got)
	}
}

func TestRebuildKeepsNarratorOnTheSameCharacter(t *testing.T) {
	book := &types.BookData{
		StoryBible: types.StoryBible{
			Characters: []types.Character{
				{ID: "entity-1", Name: "Orsa", IsAutoDetected: true},
				{ID: "entity-2", Name: "Dunmar", IsAutoDetected: true},
			},
			NarratorCharacterID: "entity-1",
			ChapterNarrators:    map[string]string{"ch2": "entity-2"},
		},
		Analysis: types.AnalysisData{EntityResolution: &types.EntityData{Entities: []types.EntityRecord{
			detected("entity-2", "Orsa"), detected("entity-1", "Dunmar"),
		}}},
	}
	rebuildCharactersFromEntities(book)
	if book.StoryBible.NarratorCharacterID != "entity-2" || book.StoryBible.ChapterNarrators["ch2"] != "entity-1" {
		t.Fatalf("narrators moved to other characters: %+v", book.StoryBible)
	}
}

func TestRejectingADuplicateDoesNotRejectTheCharacterSharingItsAlias(t *testing.T) {
	entities := []types.EntityRecord{detected("entity-1", "Orsa Velk", "Orsa"), detected("entity-2", "Neither Orsa", "Orsa")}
	decisions := []types.EntityDecision{{Names: []string{"Neither Orsa", "Orsa"}, Status: "rejected"}}
	ApplyEntityDecisions(entities, decisions)
	if entities[0].DetectionStatus != "accepted" || entities[1].DetectionStatus != "rejected" {
		t.Fatalf("rejection landed on the wrong entity: %+v", entities)
	}
	alone := entities[:1]
	ApplyEntityDecisions(alone, decisions)
	if alone[0].DetectionStatus != "accepted" {
		t.Fatalf("rejection moved to the surviving character: %+v", alone)
	}
}

func TestRebuildNeverRejectsAProfiledCharacter(t *testing.T) {
	entity := detected("entity-1", "Orsa")
	entity.DetectionStatus = "rejected"
	book := rebuilt([]types.Character{profiled("entity-1", "Orsa", "first")}, entity)
	requireProfile(t, characterNamed(t, book, "Orsa"), "first")
	if book.Analysis.EntityResolution.Entities[0].DetectionStatus != "accepted" {
		t.Fatalf("entity disagrees with the codex: %+v", book.Analysis.EntityResolution.Entities[0])
	}
}

func TestReindexKeepsProfilesOfCharactersSharingASurname(t *testing.T) {
	prose := `<p>Orsa Velk opened the gate. "Wait," said Orsa Velk. Mr. Velk nodded.</p>` +
		`<p>Dunmar Velk climbed the stair. "Never," said Dunmar Velk. Mr. Velk laughed.</p>`
	book := &types.BookData{Body: []types.ChapterItem{{ID: "ch1", Type: "chapter", Content: strings.Repeat(prose, 3)}}}
	IndexBook(book)
	for i := range book.StoryBible.Characters {
		character := &book.StoryBible.Characters[i]
		character.Role, character.Notes, character.Description = "protagonist", character.Name, character.Name+" description"
	}
	names := []string{"Orsa Velk", "Dunmar Velk"}
	for run := 0; run < 2; run++ {
		IndexBook(book)
		for _, name := range names {
			requireProfile(t, characterNamed(t, book, name), name)
		}
	}
}
