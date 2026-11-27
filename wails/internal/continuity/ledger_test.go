package continuity

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"draftline/internal/indexing"
	"draftline/internal/plotwalk"
	"draftline/internal/types"
)

var newLedgerKinds = []string{"ambiguous-dialogue", "age-conflict", "speaks-while-absent", "injury-conflict", "detail-conflict", "former-name"}

func person(id, name string, aliases ...string) types.Character {
	return types.Character{ID: id, Name: name, EntityKind: "person", Aliases: aliases}
}

func ledgerBook(facts []types.Fact) types.BookData {
	book := testBook()
	book.StoryBible.Characters = []types.Character{person("mara", "Mara"), person("quill", "Quill"), person("keller", "Keller")}
	book.Analysis.Plotwalk = &types.PlotwalkData{Engine: "test", Version: 1, Facts: facts}
	return book
}

func ledgerFact(id, factType string, chapter, start, end int, subjects []string, object, qualifier string) types.Fact {
	return types.Fact{ID: id, Type: factType, ChapterIndex: chapter, ParagraphIndex: 0, StartOffset: start, EndOffset: end, SubjectNames: subjects, Object: object, Qualifier: qualifier, Confidence: .8}
}

func speakerMention(id string, chapter, start, end int, name string) types.Fact {
	fact := ledgerFact(id, "presence.mention", chapter, start, end, []string{name}, "", "speaker")
	fact.Producer = "attribution:tag"
	return fact
}

func assertNoSignal(t *testing.T, report types.ContinuityReport, kind string) {
	t.Helper()
	for _, item := range report.Signals {
		if item.Kind == kind {
			t.Fatalf("expected no %s signal, got %#v", kind, item)
		}
	}
}

func TestAmbiguousDialogueFlagsThreePresentCandidates(t *testing.T) {
	content := "<p>Mara entered the bar. Quill walked in behind her. Keller entered last.</p><p>“Enough of this.”</p><p>“Fine.”</p>"
	book := ledgerBook(nil)
	book.Body[0].Content = content
	text := indexing.StripHTMLForAnalysis(content)
	at := func(fragment string) (int, int) {
		start := strings.Index(text, fragment)
		if start < 0 {
			t.Fatalf("fixture fragment %q not found", fragment)
		}
		return start, start + len(fragment)
	}
	maraStart, maraEnd := at("Mara")
	quillStart, quillEnd := at("Quill")
	kellerStart, kellerEnd := at("Keller")
	lineStart, lineEnd := at("“Enough of this.”")
	altStart, altEnd := at("“Fine.”")
	book.Analysis.Plotwalk.Facts = []types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, maraStart, maraEnd, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, quillStart, quillEnd, "Quill"),
		ledgerFact("f-keller", "presence.enter", 0, kellerStart, kellerEnd, []string{"Keller"}, "", ""),
		ledgerFact("f-line", "speech.unattributed", 0, lineStart, lineEnd, nil, "", "none"),
		ledgerFact("f-alt", "speech.line", 0, altStart, altEnd, []string{"Mara"}, "", "alternation"),
	}

	report := Build(book)
	found := 0
	for _, item := range report.Signals {
		if item.Kind != "ambiguous-dialogue" {
			continue
		}
		found++
		if item.Title != "Ambiguous speaker; candidates: Mara, Quill, Keller" {
			t.Fatalf("unexpected title %q", item.Title)
		}
		if item.Category != "dialogue" || item.Severity != "review" || len(item.CharacterIDs) != 3 {
			t.Fatalf("unexpected signal shape %#v", item)
		}
	}
	// The alternation line guesses Mara, a scene participant, so only the
	// guessless line is worth a review question.
	if found != 1 {
		t.Fatalf("expected only the guessless line flagged, got %d", found)
	}
	line := assertSignal(t, report, "ambiguous-dialogue")
	source := line.Sources[0]
	if source.Text != "“Enough of this.”" || source.Section != "body" || source.SectionIndex != 0 || source.ChapterID != "chapter-1" || source.EvidenceID == "" {
		t.Fatalf("expected navigable source, got %#v", source)
	}
}

func TestAmbiguousDialogueStaysSilentWithTwoPresent(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		ledgerFact("f-quill", "presence.mention", 0, 10, 15, []string{"Quill"}, "", "named"),
		ledgerFact("f-line", "speech.unattributed", 0, 30, 40, nil, "", "none"),
	})
	assertNoSignal(t, Build(book), "ambiguous-dialogue")
}

func TestAmbiguousDialogueBucketsPresenceByScene(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, 10, 15, "Quill"),
		ledgerFact("f-keller", "presence.enter", 0, 20, 26, []string{"Keller"}, "", ""),
		ledgerFact("f-break", "scene.break", 0, 40, 45, nil, "", ""),
		ledgerFact("f-line", "speech.unattributed", 0, 50, 60, nil, "", "none"),
	})
	assertNoSignal(t, Build(book), "ambiguous-dialogue")
}

func TestAgeConflictFlagsDifferingAges(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("age-1", "attr.claim", 0, 10, 20, []string{"Mara"}, "33 years old", "age"),
		ledgerFact("age-2", "attr.claim", 2, 10, 20, []string{"Mara"}, "31 years old", "age"),
	})
	item := assertSignal(t, Build(book), "age-conflict")
	if item.Title != "Mara is 33 in chapter 1 and 31 in chapter 3" {
		t.Fatalf("unexpected title %q", item.Title)
	}
	if len(item.Sources) != 2 || item.Severity != "review" || item.Category != "facts" || !contains(item.CharacterIDs, "mara") {
		t.Fatalf("unexpected signal shape %#v", item)
	}
}

func TestAgeConflictStaysSilentAcrossBackwardTimeCue(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("age-1", "attr.claim", 0, 10, 20, []string{"Mara"}, "33 years old", "age"),
		ledgerFact("cue", "time.relative", 1, 10, 20, nil, "two years ago", ""),
		ledgerFact("age-2", "attr.claim", 2, 10, 20, []string{"Mara"}, "31 years old", "age"),
	})
	assertNoSignal(t, Build(book), "age-conflict")

	same := ledgerBook([]types.Fact{
		ledgerFact("age-1", "attr.claim", 0, 10, 20, []string{"Mara"}, "33 years old", "age"),
		ledgerFact("age-2", "attr.claim", 2, 10, 20, []string{"Mara"}, "33 years old", "age"),
	})
	assertNoSignal(t, Build(same), "age-conflict")
}

func TestSpeaksWhileAbsentObservation(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, 10, 15, "Quill"),
		ledgerFact("f-line", "speech.line", 0, 30, 40, []string{"Keller"}, "", "tag"),
	})
	item := assertSignal(t, Build(book), "speaks-while-absent")
	if item.Title != "Keller speaks in a scene with no record of them present" {
		t.Fatalf("unexpected title %q", item.Title)
	}
	if item.Severity != "info" || item.Category != "characters" || !contains(item.CharacterIDs, "keller") {
		t.Fatalf("unexpected signal shape %#v", item)
	}
}

func TestSpeaksWhileAbsentStaysSilentConservatively(t *testing.T) {
	// A scene with no presence facts at all proves nothing.
	silent := ledgerBook([]types.Fact{
		ledgerFact("f-line", "speech.line", 0, 30, 40, []string{"Keller"}, "", "tag"),
	})
	assertNoSignal(t, Build(silent), "speaks-while-absent")

	// An unconfirmed subject never becomes a claim about a character.
	stranger := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		ledgerFact("f-line", "speech.line", 0, 30, 40, []string{"Stranger"}, "", "tag"),
	})
	assertNoSignal(t, Build(stranger), "speaks-while-absent")

	// A non-binding tier is guesswork, not evidence of the speaker.
	weak := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		ledgerFact("f-line", "speech.line", 0, 30, 40, []string{"Keller"}, "", "alternation"),
	})
	assertNoSignal(t, Build(weak), "speaks-while-absent")
}

func TestInjuryConflictFlagsOppositeSides(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("inj-1", "attr.claim", 0, 10, 20, []string{"Keller"}, "right shoulder", "injury"),
		ledgerFact("inj-2", "attr.claim", 2, 10, 20, []string{"Keller"}, "left shoulder", "injury"),
	})
	item := assertSignal(t, Build(book), "injury-conflict")
	if item.Title != "Keller's shoulder is right in chapter 1 and left in chapter 3" {
		t.Fatalf("unexpected title %q", item.Title)
	}
	if len(item.Sources) != 2 || item.Severity != "review" || item.Category != "facts" {
		t.Fatalf("unexpected signal shape %#v", item)
	}
}

func TestInjuryConflictStaysSilentWithoutBothSides(t *testing.T) {
	sameSide := ledgerBook([]types.Fact{
		ledgerFact("inj-1", "attr.claim", 0, 10, 20, []string{"Keller"}, "right shoulder", "injury"),
		ledgerFact("inj-2", "attr.claim", 2, 10, 20, []string{"Keller"}, "right shoulder", "injury"),
	})
	assertNoSignal(t, Build(sameSide), "injury-conflict")

	sideless := ledgerBook([]types.Fact{
		ledgerFact("inj-1", "attr.claim", 0, 10, 20, []string{"Keller"}, "shoulder", "injury"),
		ledgerFact("inj-2", "attr.claim", 2, 10, 20, []string{"Keller"}, "left shoulder", "injury"),
	})
	assertNoSignal(t, Build(sideless), "injury-conflict")

	differentPart := ledgerBook([]types.Fact{
		ledgerFact("inj-1", "attr.claim", 0, 10, 20, []string{"Keller"}, "right shoulder", "injury"),
		ledgerFact("inj-2", "attr.claim", 2, 10, 20, []string{"Keller"}, "left knee", "injury"),
	})
	assertNoSignal(t, Build(differentPart), "injury-conflict")
}

func TestDetailConflictFlagsLexiconModifiers(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("det-1", "entity.detail", 1, 10, 20, []string{"RocBar"}, "metal facade", ""),
		ledgerFact("det-2", "entity.detail", 4, 10, 20, []string{"RocBar"}, "wood facade", ""),
	})
	item := assertSignal(t, Build(book), "detail-conflict")
	if item.Title != "RocBar's facade is metal in chapter 2 and wood in chapter 5" {
		t.Fatalf("unexpected title %q", item.Title)
	}
	if len(item.Sources) != 2 || item.Severity != "review" || item.Category != "facts" {
		t.Fatalf("unexpected signal shape %#v", item)
	}
}

func TestDetailConflictStaysSilentOutsideLexiconOrSameMaterial(t *testing.T) {
	offLexicon := ledgerBook([]types.Fact{
		ledgerFact("det-1", "entity.detail", 0, 10, 20, []string{"RocBar"}, "red door", ""),
		ledgerFact("det-2", "entity.detail", 2, 10, 20, []string{"RocBar"}, "heavy door", ""),
	})
	assertNoSignal(t, Build(offLexicon), "detail-conflict")

	variant := ledgerBook([]types.Fact{
		ledgerFact("det-1", "entity.detail", 0, 10, 20, []string{"RocBar"}, "wooden facade", ""),
		ledgerFact("det-2", "entity.detail", 2, 10, 20, []string{"RocBar"}, "wood facade", ""),
	})
	assertNoSignal(t, Build(variant), "detail-conflict")
}

func TestFormerNameStillUsedAfterRename(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("alias", "entity.alias", 0, 10, 20, []string{"RocBar"}, "Oxhouse", "former-name"),
		ledgerFact("loc", "setting.location", 2, 10, 20, nil, "Oxhouse", "proper"),
	})
	item := assertSignal(t, Build(book), "former-name")
	if item.Title != "RocBar is still called Oxhouse after the rename" {
		t.Fatalf("unexpected title %q", item.Title)
	}
	if item.Severity != "info" || len(item.Sources) != 2 {
		t.Fatalf("unexpected signal shape %#v", item)
	}
}

func TestFormerNameStaysSilentWithoutLaterUse(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("alias", "entity.alias", 2, 10, 20, []string{"RocBar"}, "Oxhouse", "former-name"),
		ledgerFact("loc", "setting.location", 2, 30, 40, nil, "Oxhouse", "proper"),
		ledgerFact("earlier", "setting.location", 0, 10, 20, nil, "Oxhouse", "proper"),
	})
	assertNoSignal(t, Build(book), "former-name")
}

func TestLedgerFamiliesStaySilentWithoutALedger(t *testing.T) {
	book := ledgerBook(nil)
	book.Analysis.Plotwalk = nil
	report := Build(book)
	if !report.Success {
		t.Fatalf("expected success without a ledger, got %q", report.Error)
	}
	for _, kind := range newLedgerKinds {
		assertNoSignal(t, report, kind)
	}

	empty := ledgerBook(nil)
	report = Build(empty)
	if !report.Success {
		t.Fatalf("expected success with an empty ledger, got %q", report.Error)
	}
	for _, kind := range newLedgerKinds {
		assertNoSignal(t, report, kind)
	}
}

func TestMissingGivenNameUsesLedgerNameForms(t *testing.T) {
	buildWith := func(form string) types.ContinuityReport {
		book := testBook()
		keller := person("keller", "Keller")
		keller.MentionCount = 6
		book.StoryBible.Characters = []types.Character{keller}
		if form != "" {
			book.Analysis.Plotwalk = &types.PlotwalkData{Engine: "test", Facts: []types.Fact{
				ledgerFact("nf", "name.form", 0, 0, 6, []string{"Keller"}, "Keller", form),
			}}
		}
		return Build(book)
	}

	surname := assertSignal(t, buildWith("surname"), "missing-given-name")
	if surname.Title != "Keller is known only by title and surname" {
		t.Fatalf("unexpected surname title %q", surname.Title)
	}
	given := assertSignal(t, buildWith("given-presumed"), "missing-given-name")
	if given.Title != "Keller is known only by a given name" {
		t.Fatalf("unexpected given-name title %q", given.Title)
	}
	assertNoSignal(t, buildWith("full"), "missing-given-name")
	unproven := assertSignal(t, buildWith(""), "missing-given-name")
	if unproven.Title != "Keller has no established given name" {
		t.Fatalf("expected unchanged default title, got %q", unproven.Title)
	}
}

func TestWidenedHonorificsRecognizeMoreTitles(t *testing.T) {
	book := testBook()
	brindle := person("brindle", "Brindle", "Agent Brindle")
	brindle.MentionCount = 7
	book.StoryBible.Characters = []types.Character{brindle}
	// "Agent" was not in the old private title map, so "Agent Brindle" used to
	// read as a given name plus surname and silence this question.
	assertSignal(t, Build(book), "missing-given-name")
}

// legacySignalID replicates the stored-decision ID formula with the exact
// pre-change kind and title strings, pinning the legacy families' identities.
func legacySignalID(kind, title string, sources ...[2]string) string {
	key := kind + "\x00" + title
	for _, source := range sources {
		key += "\x00" + source[0] + "\x00" + source[1]
	}
	sum := sha256.Sum256([]byte(key))
	return "continuity-" + hex.EncodeToString(sum[:8])
}

func TestLegacySignalIdentitiesAreByteIdentical(t *testing.T) {
	characters := testBook()
	characters.StoryBible.Characters = []types.Character{
		{ID: "ruiz", Name: "Ruiz", EntityKind: "person", IsAutoDetected: true, DetectionStatus: "accepted", DetectionScore: .99, Aliases: []string{"Detective Ruiz"}, MentionCount: 12, ChapterMentions: map[int]int{0: 4, 1: 8}},
		{ID: "kyle", Name: "Kyle", EntityKind: "person", IsAutoDetected: true, DetectionStatus: "accepted", DetectionScore: .95, MentionCount: 1, FirstChapter: 4, ChapterMentions: map[int]int{4: 1}},
	}
	characters.Analysis.Evidence.Records = []types.EvidenceRecord{
		evidence("ruiz-source", 0, 10, "Ruiz entered the station.", "fact", "state", []string{"ruiz"}, []string{"Ruiz"}),
		evidence("kyle-source", 4, 10, "Kyle walked in and was never seen again.", "event", "introduction", []string{"kyle"}, []string{"Kyle"}),
	}
	report := Build(characters)
	if got, want := assertSignal(t, report, "missing-given-name").ID, legacySignalID("missing-given-name", "Ruiz has no established given name", [2]string{"ruiz-source", "chapter-1"}); got != want {
		t.Fatalf("missing-given-name ID drifted: got %s want %s", got, want)
	}
	if got, want := assertSignal(t, report, "one-chapter-character").ID, legacySignalID("one-chapter-character", "Kyle appears in only one chapter", [2]string{"kyle-source", "chapter-5"}); got != want {
		t.Fatalf("one-chapter-character ID drifted: got %s want %s", got, want)
	}

	knowledge := testBook()
	knowledge.Analysis.Evidence.Records = []types.EvidenceRecord{
		knowledgeEvidence("knows", 0, 10, "Hanlon knew the tunnel was sealed.", "knows"),
		knowledgeEvidence("negative", 1, 10, "Hanlon did not know the tunnel was sealed.", "does_not_know"),
		knowledgeEvidence("learned", 2, 10, "Hanlon learned the tunnel was sealed.", "learned"),
	}
	report = Build(knowledge)
	if got, want := assertSignal(t, report, "knowledge-reversal").ID, legacySignalID("knowledge-reversal", "Daniel Hanlon may reverse an established knowledge state", [2]string{"knows", "chapter-1"}, [2]string{"negative", "chapter-2"}); got != want {
		t.Fatalf("knowledge-reversal ID drifted: got %s want %s", got, want)
	}
	if got, want := assertSignal(t, report, "knowledge-order").ID, legacySignalID("knowledge-order", "Daniel Hanlon appears to know something before learning it", [2]string{"knows", "chapter-1"}, [2]string{"learned", "chapter-3"}); got != want {
		t.Fatalf("knowledge-order ID drifted: got %s want %s", got, want)
	}

	attributes := testBook()
	attributes.Analysis.Evidence.Records = []types.EvidenceRecord{
		evidence("blue", 0, 10, "Hanlon's eyes were blue.", "fact", "state", []string{"hanlon"}, []string{"Daniel Hanlon"}),
		evidence("green", 2, 10, "Hanlon's eyes were green.", "fact", "state", []string{"hanlon"}, []string{"Daniel Hanlon"}),
	}
	report = Build(attributes)
	if got, want := assertSignal(t, report, "attribute-conflict").ID, legacySignalID("attribute-conflict", "Daniel Hanlon has conflicting eye color details", [2]string{"blue", "chapter-1"}, [2]string{"green", "chapter-3"}); got != want {
		t.Fatalf("attribute-conflict ID drifted: got %s want %s", got, want)
	}

	clocks := testBook()
	first := evidence("first", 0, 10, "Hanlon arrived at 9:30.", "event", "transition", []string{"hanlon"}, []string{"Daniel Hanlon"})
	first.TimeExpressions = []string{"9:30"}
	first.ParagraphIndex = 1
	second := evidence("second", 0, 20, "Ruiz entered at 8:00.", "event", "transition", []string{"ruiz"}, []string{"Ruiz"})
	second.TimeExpressions = []string{"8:00"}
	second.ParagraphIndex = 2
	clocks.Analysis.Evidence.Records = []types.EvidenceRecord{first, second}
	report = Build(clocks)
	if got, want := assertSignal(t, report, "clock-regression").ID, legacySignalID("clock-regression", "Chapter 1 may move backward in clock time", [2]string{"first", "chapter-1"}, [2]string{"second", "chapter-1"}); got != want {
		t.Fatalf("clock-regression ID drifted: got %s want %s", got, want)
	}
}

func TestLedgerFamiliesSkipStaleChapters(t *testing.T) {
	content := "<p>Mara entered the bar. Quill walked in behind her. Keller entered last.</p><p>“Enough of this.”</p>"
	book := ledgerBook(nil)
	book.Body[0].Content = content
	text := indexing.StripHTMLForAnalysis(content)
	at := func(fragment string) (int, int) {
		start := strings.Index(text, fragment)
		if start < 0 {
			t.Fatalf("fixture fragment %q not found", fragment)
		}
		return start, start + len(fragment)
	}
	maraStart, maraEnd := at("Mara")
	quillStart, quillEnd := at("Quill")
	kellerStart, kellerEnd := at("Keller")
	lineStart, lineEnd := at("“Enough of this.”")
	book.Analysis.Plotwalk.Facts = []types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, maraStart, maraEnd, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, quillStart, quillEnd, "Quill"),
		ledgerFact("f-keller", "presence.enter", 0, kellerStart, kellerEnd, []string{"Keller"}, "", ""),
		ledgerFact("f-line", "speech.unattributed", 0, lineStart, lineEnd, nil, "", "none"),
	}

	book.Analysis.Plotwalk.ChapterHashes = map[int]string{0: "stale-key"}
	report := Build(book)
	if !report.Success {
		t.Fatalf("expected success with a stale ledger, got %q", report.Error)
	}
	assertNoSignal(t, report, "ambiguous-dialogue")

	book.Analysis.Plotwalk.Engine = plotwalk.Engine
	book.Analysis.Plotwalk.ChapterHashes = plotwalk.ChapterKeys(&book, indexing.AllChapters(&book))
	report = Build(book)
	if !report.Success {
		t.Fatalf("expected success with a current ledger, got %q", report.Error)
	}
	assertSignal(t, report, "ambiguous-dialogue")
}

func TestAmbiguousDialogueIgnoresDiscussedCharacters(t *testing.T) {
	// Two people talk; a third is only mentioned in narration recollection.
	book := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, 10, 15, "Quill"),
		ledgerFact("f-keller", "presence.mention", 0, 20, 26, []string{"Keller"}, "", "named"),
		ledgerFact("f-line", "speech.unattributed", 0, 30, 40, nil, "", "none"),
	})
	assertNoSignal(t, Build(book), "ambiguous-dialogue")
}

func TestAmbiguousDialogueRequiresNearbyParticipants(t *testing.T) {
	// A breakless chapter is one formal scene; a third speaker far away must
	// not make a two-hander conversation ambiguous.
	facts := []types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, 10, 15, "Quill"),
		ledgerFact("f-line", "speech.unattributed", 0, 30, 40, nil, "", "none"),
		ledgerFact("f-keller", "speech.line", 0, 900, 910, []string{"Keller"}, "", "tag"),
	}
	facts[3].ParagraphIndex = 40
	book := ledgerBook(facts)
	assertNoSignal(t, Build(book), "ambiguous-dialogue")

	near := []types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, 10, 15, "Quill"),
		ledgerFact("f-line", "speech.unattributed", 0, 30, 40, nil, "", "none"),
		ledgerFact("f-keller", "speech.line", 0, 60, 70, []string{"Keller"}, "", "tag"),
	}
	near[3].ParagraphIndex = 3
	assertSignal(t, Build(ledgerBook(near)), "ambiguous-dialogue")
}

func TestGuessedSpeechManufacturesNoParticipant(t *testing.T) {
	// A continuation chain seeded by an alternation guess must not become
	// the third participant that flags its neighbors.
	book := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, 10, 15, "Quill"),
		ledgerFact("f-ghost", "speech.line", 0, 20, 26, []string{"Keller"}, "", "continuation"),
		ledgerFact("f-line", "speech.unattributed", 0, 30, 40, nil, "", "none"),
	})
	assertNoSignal(t, Build(book), "ambiguous-dialogue")
}

func TestAmbiguousDialogueTrustsInSceneGuesses(t *testing.T) {
	bindingLine := func(id string, start, end int, name string) types.Fact {
		fact := ledgerFact(id, "speech.line", 0, start, end, []string{name}, "", "tag")
		fact.Producer = "attribution:tag"
		return fact
	}
	book := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, 10, 15, "Quill"),
		ledgerFact("f-keller", "presence.enter", 0, 20, 26, []string{"Keller"}, "", ""),
		bindingLine("f-quill-line", 30, 40, "Quill"),
		ledgerFact("f-guess", "speech.unattributed", 0, 50, 60, []string{"Quill"}, "", "alternation"),
	})
	assertNoSignal(t, Build(book), "ambiguous-dialogue")
}

func TestAmbiguousDialogueStillFlagsColdGuesses(t *testing.T) {
	book := ledgerBook([]types.Fact{
		ledgerFact("f-mara", "presence.enter", 0, 0, 4, []string{"Mara"}, "", ""),
		speakerMention("f-quill", 0, 10, 15, "Quill"),
		ledgerFact("f-keller", "presence.enter", 0, 20, 26, []string{"Keller"}, "", ""),
		ledgerFact("f-guess", "speech.unattributed", 0, 50, 60, []string{"Varga"}, "", "alternation"),
	})
	assertSignal(t, Build(book), "ambiguous-dialogue")
}
