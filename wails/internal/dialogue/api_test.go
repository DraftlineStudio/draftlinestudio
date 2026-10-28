package dialogue

import "testing"

func apiRoster() []RosterEntry {
	return []RosterEntry{
		{Key: "mara", Name: "Mara"},
		{Key: "quill", Name: "Quill", Aliases: []string{"Old Quill"}},
	}
}

func TestAttributeChapterSentences(t *testing.T) {
	text := "Mara crossed the orchard.\n\n" +
		"“The gate is stuck,” Mara said.\n\n" +
		"“Then climb,” Quill said."
	results := AttributeChapter(text, apiRoster())
	if len(results) != 3 {
		t.Fatalf("got %d sentences, want 3", len(results))
	}
	first := results[0]
	if first.Kind != "narration" || first.Speaker != "narrator" {
		t.Fatalf("narration sentence read as %q spoken by %q", first.Kind, first.Speaker)
	}
	if first.Start != 0 || text[first.Start:first.End] != "Mara crossed the orchard." {
		t.Fatalf("offsets %d..%d select %q", first.Start, first.End, text[first.Start:first.End])
	}
	second := results[1]
	if second.Speaker != "mara" || second.Tier != "tag" {
		t.Fatalf("tagged line attributed to %q via %q", second.Speaker, second.Tier)
	}
	if second.Confidence != confidenceByTier["tag"] {
		t.Fatalf("tag confidence %v, want %v", second.Confidence, confidenceByTier["tag"])
	}
	if second.Block != 1 {
		t.Fatalf("second sentence in block %d, want 1", second.Block)
	}
	if len(second.QuotedRanges) == 0 {
		t.Fatal("tagged line carries no quoted ranges")
	}
	quoted := text[second.QuotedRanges[0][0]:second.QuotedRanges[0][1]]
	if quoted != "“The gate is stuck,”" {
		t.Fatalf("quoted range selects %q", quoted)
	}
	third := results[2]
	if third.Speaker != "quill" {
		t.Fatalf("third line attributed to %q, want quill", third.Speaker)
	}
}

func TestAttributeChapterEmpty(t *testing.T) {
	if results := AttributeChapter("", apiRoster()); results != nil {
		t.Fatalf("empty chapter yielded %d sentences", len(results))
	}
}

func TestMentionFinder(t *testing.T) {
	finder := NewMentionFinder(apiRoster())
	text := "Old Quill waved Mara through. Marathon was not a name here."
	mentions := finder.Find(text)
	if len(mentions) != 2 {
		t.Fatalf("got %d mentions, want 2: %+v", len(mentions), mentions)
	}
	if mentions[0].Key != "quill" || text[mentions[0].Start:mentions[0].End] != "Old Quill" {
		t.Fatalf("first mention %+v selects %q", mentions[0], text[mentions[0].Start:mentions[0].End])
	}
	if mentions[1].Key != "mara" || text[mentions[1].Start:mentions[1].End] != "Mara" {
		t.Fatalf("second mention %+v selects %q", mentions[1], text[mentions[1].Start:mentions[1].End])
	}
}

func TestIsSceneSeparator(t *testing.T) {
	if !IsSceneSeparator("* * *") {
		t.Fatal("* * * not read as a scene separator")
	}
	if IsSceneSeparator("The stars were out.") {
		t.Fatal("prose read as a scene separator")
	}
}
