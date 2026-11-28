package plotwalk

import (
	"testing"

	"draftline/internal/types"
)

func testBook(content string) *types.BookData {
	book := &types.BookData{Body: []types.ChapterItem{{Type: "chapter", Title: "One", Content: content}}}
	book.StoryBible.Characters = []types.Character{{ID: "c1", Name: "Mara"}, {ID: "c2", Name: "Quill"}}
	return book
}

func TestAnalyzeBuildsLedgerAndReusesUnchangedChapters(t *testing.T) {
	book := testBook("<p>Mara stepped into Quill's workshop.</p>")
	first := Analyze(book, book.Body, nil)
	if first.Engine != Engine || len(first.Facts) == 0 {
		t.Fatalf("first run: %+v", first)
	}
	found := false
	for _, fact := range first.Facts {
		if fact.Type == "setting.location" && fact.Object == "Quill's workshop" {
			found = true
		}
	}
	if !found {
		t.Fatalf("location fact missing: %+v", first.Facts)
	}

	// A sentinel on the prior facts proves an unchanged chapter is reused,
	// not recomputed.
	first.Facts[0].Producer = "sentinel"
	book.Analysis.Plotwalk = first
	second := Analyze(book, book.Body, nil)
	if second.Facts[0].Producer != "sentinel" {
		t.Fatal("unchanged chapter was recomputed")
	}

	book.Body[0].Content = "<p>Mara stepped into Quill's workshop again.</p>"
	third := Analyze(book, book.Body, nil)
	if len(third.Facts) == 0 || third.Facts[0].Producer == "sentinel" {
		t.Fatal("changed chapter was not recomputed")
	}
}

func TestAnalyzeAttributesBothQuotesToUnconfirmedPerson(t *testing.T) {
	for _, status := range []string{"review", "rejected"} {
		t.Run(status, func(t *testing.T) {
			book := testBook("<p>“Is the kiln cool?” Tavren spoke over the hum of the vent. “The glaze still looks wet.”</p>")
			book.Analysis.Plotwalk = Analyze(book, book.Body, nil)
			book.Analysis.EntityResolution = &types.EntityData{Entities: []types.EntityRecord{
				{Canonical: "Tavren Ossick", Kind: "person", DetectionStatus: status},
			}}

			ledger := Analyze(book, book.Body, nil)
			lines := 0
			for _, fact := range ledger.Facts {
				switch fact.Type {
				case "speech.unattributed":
					t.Fatalf("tagged quote was flagged for review: %+v", fact)
				case "speech.line":
					if len(fact.SubjectNames) != 1 || fact.SubjectNames[0] != "Tavren Ossick" ||
						(fact.Qualifier != "tag" && fact.Qualifier != "adjacent-tag") {
						t.Fatalf("want an explicit tag for Tavren Ossick, got %+v", fact)
					}
					lines++
				}
			}
			if lines != 2 {
				t.Fatalf("got %d attributed lines, want 2", lines)
			}
		})
	}
}

func TestAnalyzeSeedsCanonFromPlaceEntities(t *testing.T) {
	book := testBook("<p>RocBar came next on the list.</p>")
	book.Analysis.EntityResolution = &types.EntityData{Entities: []types.EntityRecord{
		{Canonical: "RocBar", Kind: "place"},
	}}
	result := Analyze(book, book.Body, nil)
	refs := 0
	for _, fact := range result.Facts {
		if fact.Type == "setting.location" && fact.Qualifier == "reference" && fact.Object == "RocBar" {
			refs++
		}
	}
	if refs != 1 {
		t.Fatalf("book-level canon did not resolve the reference: %+v", result.Facts)
	}
}

func TestAuthorSpeakerDecisionUpgradesFact(t *testing.T) {
	book := &types.BookData{Body: []types.ChapterItem{{
		ID: "ch1", Type: "chapter",
		Content: "<p>Mara entered with Quill and Keller.</p><p>“Enough of this.”</p>",
	}}}
	book.StoryBible.Characters = []types.Character{
		{ID: "c-mara", Name: "Mara"}, {ID: "c-quill", Name: "Quill"}, {ID: "c-keller", Name: "Keller"},
	}
	first := Analyze(book, book.Body, nil)
	var target string
	for _, fact := range first.Facts {
		if fact.Type == "speech.unattributed" {
			target = fact.ID
		}
	}
	if target == "" {
		t.Fatalf("fixture produced no unattributed speech: %+v", first.Facts)
	}
	book.Analysis.Continuity = &types.ContinuityData{Decisions: []types.ContinuityDecision{{
		SignalID: "continuity-test", Status: "attributed",
		SpeakerCharacterID: "c-quill", SpeakerName: "Quill", FactID: target,
	}}}
	second := Analyze(book, book.Body, nil)
	for _, fact := range second.Facts {
		if fact.ID != target {
			continue
		}
		if fact.Type != "speech.line" || fact.Qualifier != "author" || fact.Confidence != 1 ||
			len(fact.SubjectNames) != 1 || fact.SubjectNames[0] != "Quill" {
			t.Fatalf("decision not applied: %+v", fact)
		}
		return
	}
	t.Fatalf("decided fact vanished: %+v", second.Facts)
}
