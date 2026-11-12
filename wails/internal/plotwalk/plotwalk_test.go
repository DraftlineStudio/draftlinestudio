package plotwalk

import (
	"testing"

	"draftline/internal/dialogue"
	"draftline/internal/types"
)

func testRoster() []dialogue.RosterEntry {
	return []dialogue.RosterEntry{
		{Key: "mara", Name: "Mara"},
		{Key: "quill", Name: "Quill"},
		{Key: "keller", Name: "Keller"},
	}
}

func extract(t *testing.T, text string) []types.Fact {
	t.Helper()
	return ExtractChapter(ChapterInput{Text: text}, testRoster())
}

func factsOfType(facts []types.Fact, factType string) []types.Fact {
	var out []types.Fact
	for _, fact := range facts {
		if fact.Type == factType {
			out = append(out, fact)
		}
	}
	return out
}

func firstSubject(fact types.Fact) string {
	if len(fact.SubjectNames) == 0 {
		return ""
	}
	return fact.SubjectNames[0]
}

func TestExtractChapterDeterministic(t *testing.T) {
	text := "Mara entered the mill at 6:40. “I knew the wheel would stick,” Mara said."
	first := extract(t, text)
	second := extract(t, text)
	if len(first) == 0 {
		t.Fatal("no facts extracted")
	}
	if len(first) != len(second) {
		t.Fatalf("runs disagree: %d vs %d facts", len(first), len(second))
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("fact %d changed ID between runs: %s vs %s", i, first[i].ID, second[i].ID)
		}
	}
}

func TestFactIDsLapseWithProse(t *testing.T) {
	before := extract(t, "Mara entered the mill.")
	after := extract(t, "Mara entered the old mill.")
	enterBefore := factsOfType(before, "presence.enter")
	enterAfter := factsOfType(after, "presence.enter")
	if len(enterBefore) != 1 || len(enterAfter) != 1 {
		t.Fatalf("expected one enter fact each, got %d and %d", len(enterBefore), len(enterAfter))
	}
	if enterBefore[0].ID == enterAfter[0].ID {
		t.Fatal("fact ID survived a prose change; decisions keyed to it would go stale silently")
	}
}

func TestExtractChapterEmpty(t *testing.T) {
	if facts := extract(t, "   \n\n  "); facts != nil {
		t.Fatalf("blank chapter produced %d facts", len(facts))
	}
}

func TestFactsAreSourceOrdered(t *testing.T) {
	text := "Quill arrived at dawn.\n\n“The ledger is short,” Quill said. Mara frowned at nine o'clock tea."
	facts := extract(t, text)
	for i := 1; i < len(facts); i++ {
		if facts[i].StartOffset < facts[i-1].StartOffset {
			t.Fatalf("facts out of source order at %d: %d after %d", i, facts[i].StartOffset, facts[i-1].StartOffset)
		}
	}
}

func TestCacheKeyChangesWithRosterAndEngine(t *testing.T) {
	text := "Mara waited."
	base := CacheKey(text, testRoster(), nil, "")
	if base == CacheKey(text, testRoster()[:2], nil, "") {
		t.Fatal("cache key ignores the roster")
	}
	if base == CacheKey(text+" Quill waited too.", testRoster(), nil, "") {
		t.Fatal("cache key ignores the text")
	}
	if base == CacheKey(text, testRoster(), []string{"RocBar"}, "") {
		t.Fatal("cache key ignores known places")
	}
	if base == CacheKey(text, testRoster(), nil, "Wren") {
		t.Fatal("cache key ignores the narrator")
	}
	if base != CacheKey(text, testRoster(), nil, "") {
		t.Fatal("cache key is not deterministic")
	}
}
