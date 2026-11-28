package types

// PlotwalkData is the persisted fact ledger: every chapter's atomic facts in
// source order, the central dataset inspections and panels read instead of
// rescanning prose. It is rebuildable; chapters whose text, cast, and known
// places are unchanged keep their prior facts.
type PlotwalkData struct {
	Engine        string         `json:"engine"`
	Version       int            `json:"version"`
	ChapterHashes map[int]string `json:"chapter_hashes"`
	Facts         []Fact         `json:"facts"`

	// SuggestedNarrator is the one name the narrator-evidence facts agree
	// on in a first-person book, for the codex to offer; empty when the
	// evidence is absent or conflicting.
	SuggestedNarrator string `json:"suggested_narrator,omitempty"`
}

// Fact is one provable atomic statement about one sentence of a chapter's
// analysis plaintext: a presence change, a spoken line, a stated attribute,
// a time reference. Offsets are byte offsets into the stripped chapter text
// (internal/plaintext), the same coordinate space as EvidenceRecord and
// DialogueSpan. Subjects carry canonical names as well as entity IDs because
// entity IDs are positional and change between index runs, while names
// survive them (the DialogueSpan precedent).
type Fact struct {
	// ID is a stable hash of the chapter content hash, the fact type, the
	// source offsets, and the key subject, so decisions keyed to a fact
	// lapse when the prose that produced it changes.
	ID string `json:"id"`

	// Type names the fact family: "scene.break", "presence.enter",
	// "presence.mention", "presence.exit", "setting.location", "speech.line",
	// "speech.unattributed", "name.form", "entity.kind", "entity.detail",
	// "entity.alias", "time.clock", "time.relative", "time.daypart",
	// "attr.claim", "dialect.marker", or "knowledge.<state>".
	Type string `json:"type"`

	ChapterIndex   int    `json:"chapter_index"`
	Section        string `json:"section,omitempty"`
	SectionIndex   int    `json:"section_index,omitempty"`
	ParagraphIndex int    `json:"paragraph_index"`
	SentenceIndex  int    `json:"sentence_index"`
	StartOffset    int    `json:"start_offset"`
	EndOffset      int    `json:"end_offset"`

	// SubjectIDs are empty when extraction ran without an entity index
	// (the diagnostic CLI); SubjectNames are always set when a fact has a
	// subject.
	SubjectIDs   []string `json:"subject_ids,omitempty"`
	SubjectNames []string `json:"subject_names,omitempty"`

	// Object is the type-specific value: the attribute value ("right
	// shoulder", "33"), the dialect form, the clock time, the name form.
	Object string `json:"object,omitempty"`

	// Qualifier refines the type: the attribute name for attr.claim
	// ("age", "injury"), "first-person" for a claim bound to a speaker,
	// the attribution tier for speech facts, the region for a dialect
	// marker.
	Qualifier string `json:"qualifier,omitempty"`

	Confidence float64 `json:"confidence"`

	// Producer names the extractor and the rule tier that proved the fact
	// ("attribution:tag", "roster", "lexicon:transition"), so provenance
	// survives into every inspection built on it.
	Producer string `json:"producer,omitempty"`

	// Rule names the conversational resolution that produced an inferred or
	// ambiguous speech fact ("two_person_response", "directed_reply",
	// "multiple_possible_respondents").
	Rule string `json:"rule,omitempty"`

	// Evidence records the derivation, one human-readable step per line,
	// so every inference stays explainable where it is stored.
	Evidence []string `json:"evidence,omitempty"`
}
