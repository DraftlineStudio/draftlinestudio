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
