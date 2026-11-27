package dialogue

import (
	"strings"
	"testing"

	"draftline/internal/types"
)

func rosterOf(names ...string) []RosterEntry {
	entries := make([]RosterEntry, len(names))
	for i, name := range names {
		entries[i] = RosterEntry{Key: strings.ToLower(name), Name: name}
	}
	return entries
}

// sentencesOf segments invented paragraphs the way analyzeChapter does.
func sentencesOf(paragraphs ...string) []sentence {
	return chapterSentences(strings.Join(paragraphs, "\n\n"))
}

func TestSegmentTextSplitsProse(t *testing.T) {
	spans := segmentText("The ferry left at dawn. Nobody waved. Was that the end?")
	if len(spans) != 3 {
		t.Fatalf("expected 3 sentences, got %d", len(spans))
	}
	text := "The ferry left at dawn. Nobody waved."
	first := text[spans[0].start:spans[0].end]
	if first != "The ferry left at dawn." {
		t.Errorf("first sentence = %q", first)
	}
}

func TestSegmentTextKeepsAbbreviationsAndQuotes(t *testing.T) {
	cases := map[string]int{
		"Dr. Hale arrived late.":            1,
		"“Go away.” Then he left.":          2,
		"She paused... then knocked twice.": 1,
		"It cost 3.50 at the counter.":      1,
	}
	for text, want := range cases {
		if got := len(segmentText(text)); got != want {
			t.Errorf("%q: expected %d sentences, got %d", text, want, got)
		}
	}
}

func TestNamedTagAttribution(t *testing.T) {
	sentences := sentencesOf("“We should leave before dark,” Mara said.")
	attributed, scans := attributeSpeakers(sentences, rosterOf("Mara"))
	if len(attributed) != 1 {
		t.Fatalf("expected 1 sentence, got %d", len(attributed))
	}
	if attributed[0].speaker != "mara" || attributed[0].confidence != "tag" {
		t.Errorf("got speaker %q confidence %q", attributed[0].speaker, attributed[0].confidence)
	}
	if len(scans[0].quotedRanges) != 1 {
		t.Fatalf("expected one quoted range, got %d", len(scans[0].quotedRanges))
	}
}

func TestPreQuoteActionBeat(t *testing.T) {
	sentences := sentencesOf("Jonas set down the lantern. “It still burns.”")
	attributed, _ := attributeSpeakers(sentences, rosterOf("Jonas", "Mara"))
	last := attributed[len(attributed)-1]
	if last.speaker != "jonas" || last.confidence != "pretag" {
		t.Errorf("got speaker %q confidence %q", last.speaker, last.confidence)
	}
}

func TestAlternationHandsOff(t *testing.T) {
	sentences := sentencesOf(
		"“You counted the boats?” Mara asked.",
		"“Twice,” Jonas said.",
		"“And the oars?”",
		"“Also twice.”",
	)
	attributed, _ := attributeSpeakers(sentences, rosterOf("Mara", "Jonas"))
	// The segmenter splits a tag after ?” into its own narration sentence, so
	// compare only the dialogue lines.
	var speakers []string
	for _, a := range attributed {
		if a.kind != "narration" {
			speakers = append(speakers, a.speaker)
		}
	}
	want := []string{"mara", "jonas", "mara", "jonas"}
	if len(speakers) != len(want) {
		t.Fatalf("expected %d dialogue lines, got %v", len(want), speakers)
	}
	for i, expected := range want {
		if speakers[i] != expected {
			t.Fatalf("line %d: expected %q, got %q (all: %v)", i, expected, speakers[i], speakers)
		}
	}
}

func TestParagraphContinuationAcrossUnclosedQuote(t *testing.T) {
	sentences := sentencesOf(
		"“We walk until the ridge.", // unclosed: speech continues
		"“Then we rest,” Mara said.",
	)
	attributed, _ := attributeSpeakers(sentences, rosterOf("Mara"))
	for i, a := range attributed {
		if a.speaker != "mara" {
			t.Errorf("sentence %d: expected mara, got %q", i, a.speaker)
		}
	}
}

func TestSceneSeparatorResetsContext(t *testing.T) {
	sentences := sentencesOf(
		"“Keep rowing,” Mara said.",
		"* * *",
		"“Anyone there?”",
	)
	attributed, _ := attributeSpeakers(sentences, rosterOf("Mara"))
	last := attributed[len(attributed)-1]
	if last.speaker != speakerUnknown {
		t.Errorf("after a scene break the untagged line should be unknown, got %q", last.speaker)
	}
}

func TestPronounTagUsesGenderEvidence(t *testing.T) {
	sentences := sentencesOf(
		"Mara tied the skiff to the post. She checked the knot twice.",
		"Jonas watched from the dock. He said nothing yet.",
		"“This will hold,” she said.",
	)
	attributed, _ := attributeSpeakers(sentences, rosterOf("Mara", "Jonas"))
	last := attributed[len(attributed)-1]
	if last.speaker != "mara" {
		t.Errorf("pronoun tag should resolve to mara, got %q", last.speaker)
	}
}

func buildBook(content string, characters ...types.Character) types.BookData {
	book := types.BookData{}
	book.StoryBible.Characters = characters
	book.Body = []types.ChapterItem{{ID: "ch1", Title: "One", Content: content}}
	return book
}

func TestAnalyzeProducesSpansWithOffsets(t *testing.T) {
	book := buildBook(
		"<p>Mara pushed the door open.</p><p>“Nobody home,” Mara said.</p>",
		types.Character{ID: "c1", Name: "Mara"},
	)
	data := Analyze(&book, book.Body, nil)
	if len(data.Spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(data.Spans))
	}
	span := data.Spans[0]
	if span.SpeakerName != "Mara" || span.Attribution != "tag" {
		t.Errorf("got speaker %q attribution %q", span.SpeakerName, span.Attribution)
	}
	text := "Mara pushed the door open.\n\n“Nobody home,” Mara said."
	if quoted := text[span.StartOffset:span.EndOffset]; quoted != "“Nobody home,”" {
		t.Errorf("span text = %q", quoted)
	}
	if span.Confidence <= 0.9 {
		t.Errorf("tag confidence should be high, got %f", span.Confidence)
	}
	if span.ID == "" || data.Engine != Engine || data.Version != 1 {
		t.Errorf("span/data identity incomplete: %+v %+v", span, data)
	}
}

func TestAnalyzeSkipsUnconfirmedCharacters(t *testing.T) {
	book := buildBook(
		"<p>“Nobody home,” Mara said.</p>",
		types.Character{ID: "c1", Name: "Mara", IsAutoDetected: true, DetectionStatus: "review"},
	)
	data := Analyze(&book, book.Body, nil)
	if len(data.Spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(data.Spans))
	}
	if data.Spans[0].SpeakerName != "" || data.Spans[0].Attribution != "none" {
		t.Errorf("unconfirmed character must not attribute: %+v", data.Spans[0])
	}
}

func TestAnalyzeReusesUnchangedChapters(t *testing.T) {
	book := buildBook(
		"<p>“Nobody home,” Mara said.</p>",
		types.Character{ID: "c1", Name: "Mara"},
	)
	first := Analyze(&book, book.Body, nil)
	book.Analysis.Dialogue = first
	second := Analyze(&book, book.Body, nil)
	if len(second.Spans) != 1 || second.Spans[0].ID != first.Spans[0].ID {
		t.Errorf("unchanged chapter should reuse its spans: %+v vs %+v", first.Spans, second.Spans)
	}

	// A cast change must invalidate the cache even though the text is the same.
	book.StoryBible.Characters = append(book.StoryBible.Characters, types.Character{ID: "c2", Name: "Jonas"})
	book.Analysis.Dialogue = second
	third := Analyze(&book, book.Body, nil)
	if third.ChapterHashes[0] == second.ChapterHashes[0] {
		t.Error("roster change should change the chapter cache key")
	}
}

func TestAnalyzeMarksMixedSentences(t *testing.T) {
	book := buildBook(
		"<p>“Stay close,” Mara said, and hauled the rope through the cleat.</p>",
		types.Character{ID: "c1", Name: "Mara"},
	)
	data := Analyze(&book, book.Body, nil)
	if len(data.Spans) != 1 || data.Spans[0].Kind != "mixed" {
		t.Fatalf("expected one mixed span, got %+v", data.Spans)
	}
}

func TestSpeakerEntityIDComesFromResolution(t *testing.T) {
	book := buildBook(
		"<p>“Nobody home,” Mara said.</p>",
		types.Character{ID: "c1", Name: "Mara"},
	)
	book.Analysis.EntityResolution = &types.EntityData{
		Entities: []types.EntityRecord{{ID: "entity-3", Canonical: "Mara", CharacterID: "c1"}},
	}
	data := Analyze(&book, book.Body, nil)
	if len(data.Spans) != 1 || data.Spans[0].SpeakerEntityID != "entity-3" {
		t.Fatalf("expected entity-3, got %+v", data.Spans)
	}
}

func TestAnalyzeCountsDialogueWordsPerSpeaker(t *testing.T) {
	book := buildBook(
		"<p>Mara pushed the door open.</p><p>“Nobody home tonight,” Mara said.</p><p>“Then we wait,” Quill said.</p>",
		types.Character{ID: "c1", Name: "Mara"},
		types.Character{ID: "c2", Name: "Quill"},
	)
	data := Analyze(&book, book.Body, nil)
	if len(data.ChapterStats) != 1 {
		t.Fatalf("expected stats for 1 chapter, got %d", len(data.ChapterStats))
	}
	stats := data.ChapterStats[0]
	if stats.TotalWords == 0 || stats.DialogueWords != 6 {
		t.Fatalf("unexpected word counts: %+v", stats)
	}
	words := map[string]int{}
	for _, speaker := range stats.SpeakerWords {
		words[speaker.Name] = speaker.Words
	}
	if words["Mara"] != 3 || words["Quill"] != 3 {
		t.Fatalf("unexpected speaker words: %+v", stats.SpeakerWords)
	}

	book.Analysis.Dialogue = data
	again := Analyze(&book, book.Body, nil)
	if len(again.ChapterStats) != 1 || again.ChapterStats[0].DialogueWords != 6 {
		t.Fatalf("stats lost on cached reuse: %+v", again.ChapterStats)
	}
}

func TestBeatAttributionBySurnamePart(t *testing.T) {
	book := buildBook(
		"<p>Renee Corman and Quill argued by the window while Mara watched.</p><p>Corman tilted her head slightly. “I'm sorry?”</p>",
		types.Character{ID: "c1", Name: "Renee Corman"},
		types.Character{ID: "c2", Name: "Quill"},
		types.Character{ID: "c3", Name: "Mara"},
	)
	data := Analyze(&book, book.Body, nil)
	var speaker, tier string
	for _, span := range data.Spans {
		if span.SpeakerName != "" {
			speaker, tier = span.SpeakerName, span.Attribution
		}
	}
	if speaker != "Renee Corman" || tier != "pretag" {
		t.Fatalf("surname beat not attributed: speaker=%q tier=%q spans=%+v", speaker, tier, data.Spans)
	}
}

func TestSharedSurnamePartIdentifiesNobody(t *testing.T) {
	roster := confirmedRoster(&types.BookData{StoryBible: types.StoryBible{Characters: []types.Character{
		{ID: "c1", Name: "Marcus Webb"},
		{ID: "c2", Name: "Sarah Webb"},
	}}})
	for _, member := range roster {
		for _, alias := range member.entry.Aliases {
			if strings.EqualFold(alias, "Webb") {
				t.Fatalf("shared surname derived for %s: %v", member.entry.Name, member.entry.Aliases)
			}
			if strings.EqualFold(alias, "Marcus") || strings.EqualFold(alias, "Sarah") {
				continue
			}
		}
	}
	if len(roster) != 2 {
		t.Fatalf("roster lost members: %+v", roster)
	}
}

func TestPronounTagBindsThroughInSentenceGender(t *testing.T) {
	text := "“Warden Varga,” she said evenly. “Good of you to come.”\n\nNot that the summons left a choice.\n\n“Keeper,” he said. The word landed harder than he meant, and he let it stand.\n\nCorman narrowed her eyes at the ledger. “Say that again?”"
	roster := []RosterEntry{{Key: "varga", Name: "Varga"}, {Key: "corman", Name: "Corman"}}
	results := AttributeChapter(text, roster)
	byText := func(fragment string) SentenceResult {
		for _, result := range results {
			if strings.Contains(result.Text, fragment) {
				return result
			}
		}
		t.Fatalf("no sentence containing %q", fragment)
		return SentenceResult{}
	}
	if got := byText("she said evenly"); got.Speaker != "corman" || got.Tier != "tag" {
		t.Fatalf("pronoun tag unresolved: speaker=%q tier=%q", got.Speaker, got.Tier)
	}
	if got := byText("Say that again?"); got.Speaker != "corman" || got.Tier != "pretag" {
		t.Fatalf("beat line: speaker=%q tier=%q", got.Speaker, got.Tier)
	}
	if got := byText("Keeper"); got.Speaker != "varga" || got.Tier != "tag" {
		t.Fatalf("two-hander elimination did not bind the he-tag: speaker=%q tier=%q", got.Speaker, got.Tier)
	}
}

func TestTiedGenderEvidenceBindsNobody(t *testing.T) {
	text := "Corman lowered her gaze at the door. Corman rubbed his jaw at the question.\n\n“Enough,” she said."
	roster := []RosterEntry{{Key: "corman", Name: "Corman"}, {Key: "varga", Name: "Varga"}}
	for _, result := range AttributeChapter(text, roster) {
		if strings.Contains(result.Text, "Enough") && result.Tier == "tag" {
			t.Fatalf("tied evidence still bound at tag strength: %+v", result)
		}
	}
}

func TestChapterRosterNarrowsSharedNamesToThoseNamedHere(t *testing.T) {
	roster := []RosterEntry{
		{Key: "marcus webb", Name: "Marcus Webb", Aliases: []string{"Webb"}},
		{Key: "sarah webb", Name: "Sarah Webb", Aliases: []string{"Webb"}},
	}
	text := "Marcus Webb lowered his gaze at the door.\n\n“Enough,” Webb said."
	results := AttributeChapter(text, roster)
	for _, result := range results {
		if strings.Contains(result.Text, "Enough") && (result.Speaker != "marcus webb" || result.Tier != "tag") {
			t.Fatalf("unique-in-chapter surname did not bind: %+v", result)
		}
	}

	both := "Marcus Webb faced Sarah Webb across the desk.\n\n“Enough,” Webb said."
	for _, result := range AttributeChapter(both, roster) {
		if strings.Contains(result.Text, "Enough") && result.Tier == "tag" {
			t.Fatalf("shared surname bound at tag strength with both present: %+v", result)
		}
	}
}

func TestEliminationBindsInLargerCastWhenOneRemains(t *testing.T) {
	roster := []RosterEntry{
		{Key: "corman", Name: "Corman"}, {Key: "varga", Name: "Varga"},
		{Key: "marsh", Name: "Marsh"}, {Key: "pike", Name: "Pike"},
	}
	text := "Corman narrowed her eyes at the door. Varga rubbed his jaw. Marsh lowered her gaze. Pike cleared his throat.\n\n“Enough,” she said."
	for _, result := range AttributeChapter(text, roster) {
		if strings.Contains(result.Text, "Enough") && result.Tier == "tag" && result.Speaker != "corman" && result.Speaker != "marsh" {
			t.Fatalf("elimination bound the wrong speaker: %+v", result)
		}
		if strings.Contains(result.Text, "Enough") && result.Tier == "tag" {
			t.Fatalf("two she-candidates must not bind at tag strength: %+v", result)
		}
	}
}

func TestBracketedAlternationRidesTheTrail(t *testing.T) {
	text := "Mara entered with Quill and Keller behind her. Keller gave his report first.\n\n" +
		"“You answered the call,” Keller said.\n\n“Yes, sir.”\n\n“Around midnight?”\n\n“Yes, sir.”\n\n" +
		"“And the line was dead,” Keller said.\n\n“That is not possible,” Varga said.\n\n“It is tonight.”"
	roster := []RosterEntry{{Key: "keller", Name: "Keller"}, {Key: "varga", Name: "Varga"}, {Key: "mara", Name: "Mara"}, {Key: "quill", Name: "Quill"}}
	results := AttributeChapter(text, roster)
	wants := map[string]string{
		"Yes, sir.":           "varga",
		"Around midnight?":    "keller",
		"It is tonight.":      "keller",
	}
	for _, result := range results {
		for fragment, want := range wants {
			if strings.Contains(result.Text, fragment) {
				if result.Speaker != want {
					t.Fatalf("%q bound to %q (tier %s), want %q", fragment, result.Speaker, result.Tier, want)
				}
				if result.Tier != "trail" && result.Tier != "tag" {
					t.Fatalf("%q tier %q not trail-grade", fragment, result.Tier)
				}
			}
		}
	}
}

func TestSelfIntroductionBindsSpeaker(t *testing.T) {
	text := "Mara picked up the phone and it rang twice.\n\n“This is Commissioner Varga.”\n\n“Commissioner. I need access to the vault records.”\n\n“You have it.”"
	roster := []RosterEntry{{Key: "varga", Name: "Varga", Aliases: []string{"Commissioner Varga"}}, {Key: "mara", Name: "Mara"}}
	results := AttributeChapter(text, roster)
	for _, result := range results {
		if strings.Contains(result.Text, "This is Commissioner Varga") {
			if result.Speaker != "varga" || result.Tier != "tag" {
				t.Fatalf("self-introduction bound to %q at %q, want varga at tag", result.Speaker, result.Tier)
			}
			return
		}
	}
	t.Fatal("self-introduction line not found")
}

func TestMidParagraphSpokeBeatBindsBothQuotes(t *testing.T) {
	text := "The three of them stood by the ruined shed. Mara pointed at the mound of earth. Quill crossed his arms.\n\n" +
		"“You truly mean to unearth that tractor?” Vera spoke for the first time that morning. “Would a generator not serve us better?”"
	roster := []RosterEntry{{Key: "mara", Name: "Mara"}, {Key: "quill", Name: "Quill"}, {Key: "vera", Name: "Vera"}}
	for _, result := range AttributeChapter(text, roster) {
		if result.Kind == "narration" {
			continue
		}
		if result.Speaker != "vera" || !ledgerGradeTier(result.Tier) {
			t.Fatalf("quote %.40q bound to %q at %q, want vera at a binding tier", result.Text, result.Speaker, result.Tier)
		}
	}
}

// ledgerGradeTier mirrors the continuity ledger's binding set.
func ledgerGradeTier(tier string) bool {
	switch tier {
	case "tag", "adjacent-tag", "pretag", "trail":
		return true
	}
	return false
}
