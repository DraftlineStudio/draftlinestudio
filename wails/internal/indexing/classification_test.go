package indexing

import (
	"testing"

	"draftline/internal/entityresolution"
	"draftline/internal/plotwalk"
	"draftline/internal/types"
)

func TestClassifyResolvedEntitiesTriagesCandidates(t *testing.T) {
	entities := []entityresolution.Entity{
		{ID: "person", Canonical: "Mara Ionescu", MentionIDs: []string{"m1", "m2"}, Titles: []string{"Captain"}},
		{ID: "object", Canonical: "Relay Nodes", MentionIDs: []string{"m3"}},
		{ID: "unknown", Canonical: "Veyr", MentionIDs: []string{"m4", "m5"}},
		{ID: "org", Canonical: "FleetCom", MentionIDs: []string{"m6", "m7", "m8"}},
	}
	mentions := []entityresolution.Mention{
		{ID: "m1", SentenceID: "s1", PersonEvidence: true, StrongPersonEvidence: true},
		{ID: "m2", SentenceID: "s2", PersonEvidence: true},
		{ID: "m3"},
		{ID: "m4"}, {ID: "m5"},
		{ID: "m6"}, {ID: "m7"}, {ID: "m8"},
	}

	ClassifyResolvedEntities(entities, mentions)
	if entities[0].Kind != "person" || entities[0].DetectionStatus != "accepted" {
		t.Fatalf("strong person was not accepted: %+v", entities[0])
	}
	if entities[1].Kind != "object" || entities[1].DetectionStatus != "rejected" {
		t.Fatalf("obvious object was not rejected: %+v", entities[1])
	}
	if entities[2].DetectionStatus != "review" {
		t.Fatalf("invented ambiguous name should remain reviewable: %+v", entities[2])
	}
	if entities[3].Kind != "organization" || entities[3].DetectionStatus != "review" {
		t.Fatalf("story organization should remain reviewable: %+v", entities[3])
	}
}

func TestConvertEntitiesToCharactersOmitsRejectedCandidates(t *testing.T) {
	entities := []entityresolution.Entity{
		{ID: "keep", Canonical: "Mara", MentionIDs: []string{"m1"}, DetectionStatus: "review"},
		{ID: "drop", Canonical: "Boom", MentionIDs: []string{"m2"}, DetectionStatus: "rejected"},
	}
	mentions := []entityresolution.Mention{{ID: "m1"}, {ID: "m2"}}
	characters := ConvertEntitiesToCharacters(entities, mentions)
	if len(characters) != 1 || characters[0].Name != "Mara" {
		t.Fatalf("rejected candidate leaked into Codex: %+v", characters)
	}
}

func TestUnconfirmedCandidatesDoNotEnterRelationshipMap(t *testing.T) {
	entities := []types.EntityRecord{
		{ID: "keep", MentionIDs: []string{"m1"}, DetectionStatus: "accepted"},
		{ID: "review", MentionIDs: []string{"m2"}, DetectionStatus: "review"},
		{ID: "rejected", MentionIDs: []string{"m3"}, DetectionStatus: "rejected"},
	}
	lookup := BuildMentionToEntityMap(entities)
	if lookup["m1"] != "keep" {
		t.Fatal("accepted character missing from relationship lookup")
	}
	for _, mentionID := range []string{"m2", "m3"} {
		if _, exists := lookup[mentionID]; exists {
			t.Fatalf("unconfirmed candidate %s leaked into relationship lookup", mentionID)
		}
	}
}

func TestApplyEntityDecisionsSurvivesChangedEntityIDs(t *testing.T) {
	entities := []types.EntityRecord{
		{ID: "new-id", Canonical: "Mara Ionescu", Aliases: []string{"Captain Ionescu"}, DetectionStatus: "review"},
		{ID: "noise-id", Canonical: "Wacker Drive", DetectionStatus: "review"},
	}
	decisions := []types.EntityDecision{
		{Names: []string{"Captain Ionescu"}, Status: "accepted"},
		{Names: []string{"Wacker Drive"}, Status: "rejected"},
	}

	ApplyEntityDecisions(entities, decisions)
	if entities[0].DetectionStatus != "accepted" {
		t.Fatalf("accepted author decision was not restored: %+v", entities[0])
	}
	if entities[1].DetectionStatus != "rejected" {
		t.Fatalf("rejected author decision was not restored: %+v", entities[1])
	}
}

func TestApplyEntityDecisionsSkipsAmbiguousNames(t *testing.T) {
	entities := []types.EntityRecord{
		{ID: "one", Canonical: "Alex North", Aliases: []string{"Alex"}, DetectionStatus: "review"},
		{ID: "two", Canonical: "Alex Reed", Aliases: []string{"Alex"}, DetectionStatus: "review"},
	}
	ApplyEntityDecisions(entities, []types.EntityDecision{{Names: []string{"Alex"}, Status: "rejected"}})
	for _, entity := range entities {
		if entity.DetectionStatus != "review" {
			t.Fatalf("ambiguous rule changed entity %s", entity.ID)
		}
	}
}

// An entity never seen acting, whose mentions all read as locations, is a
// place even when its name looks like a person's.
func TestClassifyResolvedEntitiesPlaceUsageOutvotesNameShape(t *testing.T) {
	entities := []entityresolution.Entity{
		{ID: "pub", Canonical: "Rossiter's", MentionIDs: []string{"p1", "p2"}},
		{ID: "owner", Canonical: "Rossiter", MentionIDs: []string{"o1", "o2"}},
	}
	mentions := []entityresolution.Mention{
		{ID: "p1", SentenceID: "s1", PlaceEvidence: true, PersonEvidence: true},
		{ID: "p2", SentenceID: "s2", PlaceEvidence: true},
		{ID: "o1", SentenceID: "s3", PersonEvidence: true, ActorEvidence: true, StrongPersonEvidence: true},
		{ID: "o2", SentenceID: "s4", PersonEvidence: true},
	}
	ClassifyResolvedEntities(entities, mentions)
	if entities[0].Kind != "place" {
		t.Fatalf("place-usage entity classified %q: %+v", entities[0].Kind, entities[0])
	}
	if entities[1].Kind != "person" {
		t.Fatalf("acting character classified %q: %+v", entities[1].Kind, entities[1])
	}
}

func TestIndexBookKeepsSpeakerIntroducedBySpokeTag(t *testing.T) {
	book := &types.BookData{Body: []types.ChapterItem{{
		ID: "ch1", Type: "chapter",
		Content: "<p>“Did the ferry leave?” Brinlow spoke through the ticket window. “I can walk to the next pier.”</p>",
	}}}
	indexed := IndexBook(book)
	if !indexed.Success {
		t.Fatal(indexed.Error)
	}
	entities := indexed.Book.Analysis.EntityResolution.Entities
	if len(entities) != 1 || entities[0].Canonical != "Brinlow" ||
		entities[0].Kind != "person" || entities[0].DetectionStatus != "review" {
		t.Fatalf("want one unconfirmed person, got %+v", entities)
	}

	ledger := plotwalk.Analyze(&indexed.Book, indexed.Book.Body, nil)
	lines := 0
	for _, fact := range ledger.Facts {
		switch fact.Type {
		case "speech.unattributed":
			t.Fatalf("tagged quote was left unattributed: %+v", fact)
		case "speech.line":
			if len(fact.SubjectNames) != 1 || fact.SubjectNames[0] != "Brinlow" {
				t.Fatalf("wrong speaker: %+v", fact)
			}
			lines++
		}
	}
	if lines != 2 {
		t.Fatalf("got %d attributed lines, want 2", lines)
	}
}
