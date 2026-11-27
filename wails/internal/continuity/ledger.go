package continuity

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"draftline/internal/indexing"
	"draftline/internal/plaintext"
	"draftline/internal/plotwalk"
	"draftline/internal/types"
)

// ledgerAgeRe pulls the leading integer out of an age claim's object.
var ledgerAgeRe = regexp.MustCompile(`^\s*(\d{1,3})\b`)

// backwardTimeCues are words in a time fact that suggest a flashback or
// recollection, screening an age comparison into silence.
var backwardTimeCues = map[string]bool{"ago": true, "earlier": true, "before": true, "younger": true, "flashback": true}

// ledgerBindingTiers are attribution tiers trusted to bind a spoken line to
// its speaker (the plotwalk producer's own notion of binding).
var ledgerBindingTiers = map[string]bool{"tag": true, "adjacent-tag": true, "pretag": true, "trail": true}

// detailModifiers is the closed contradiction-prone lexicon for entity.detail
// comparisons, mapping each color or material word to a normalized form so
// variants of the same word ("wood"/"wooden") never read as a conflict.
var detailModifiers = map[string]string{
	"amber": "amber", "auburn": "auburn", "black": "black", "blond": "blond", "blonde": "blond",
	"blue": "blue", "brown": "brown", "chestnut": "chestnut", "gray": "gray", "grey": "gray",
	"green": "green", "hazel": "hazel", "red": "red", "silver": "silver", "white": "white",
	"metal": "metal", "wood": "wood", "wooden": "wood", "brick": "brick", "stone": "stone",
	"glass": "glass", "steel": "steel", "iron": "iron", "concrete": "concrete", "chrome": "chrome",
	"copper": "copper", "brass": "brass", "marble": "marble", "tile": "tile", "vinyl": "vinyl",
}

// ledgerSignals derives review prompts from the persisted fact ledger; a
// missing or empty ledger silently produces nothing.
func ledgerSignals(book types.BookData) []types.ContinuitySignal {
	if book.Analysis.Plotwalk == nil || len(book.Analysis.Plotwalk.Facts) == 0 {
		return nil
	}
	ctx := newLedgerContext(book)
	result := []types.ContinuitySignal{}
	result = append(result, ambiguousDialogueSignals(ctx)...)
	result = append(result, ageConflictSignals(ctx)...)
	result = append(result, speaksWhileAbsentSignals(ctx)...)
	result = append(result, injuryConflictSignals(ctx)...)
	result = append(result, detailConflictSignals(ctx)...)
	result = append(result, formerNameSignals(ctx)...)
	return result
}

// ledgerContext is the shared plumbing for the fact-ledger families: ordered
// facts, chapter lookup, scene bucketing, and roster mapping.
type ledgerContext struct {
	facts    []types.Fact
	chapters []types.ChapterItem
	frontLen int
	bodyLen  int
	stripped map[int]string
	breaks   map[int][]int
	roster   map[string]types.Character
}

func newLedgerContext(book types.BookData) *ledgerContext {
	ctx := &ledgerContext{
		facts:    append([]types.Fact(nil), book.Analysis.Plotwalk.Facts...),
		chapters: indexing.AllChapters(&book),
		frontLen: len(book.FrontMatter),
		bodyLen:  len(book.Body),
		stripped: map[int]string{},
		breaks:   map[int][]int{},
		roster:   map[string]types.Character{},
	}
	// A chapter edited since its facts were built would make offsets slice the
	// wrong prose, so facts from stale chapters are dropped entirely.
	if persisted := book.Analysis.Plotwalk.ChapterHashes; len(persisted) > 0 {
		if book.Analysis.Plotwalk.Engine != plotwalk.Engine {
			// A ledger from another engine version proves nothing current.
			ctx.facts = ctx.facts[:0]
		} else {
			current := plotwalk.ChapterKeys(&book, ctx.chapters)
			fresh := ctx.facts[:0]
			for _, fact := range ctx.facts {
				if key, recorded := persisted[fact.ChapterIndex]; recorded && key == current[fact.ChapterIndex] {
					fresh = append(fresh, fact)
				}
			}
			ctx.facts = fresh
		}
	}
	sort.SliceStable(ctx.facts, func(i, j int) bool { return factLess(ctx.facts[i], ctx.facts[j]) })
	for _, fact := range ctx.facts {
		if fact.Type == "scene.break" {
			ctx.breaks[fact.ChapterIndex] = append(ctx.breaks[fact.ChapterIndex], fact.StartOffset)
		}
	}
	for _, character := range book.StoryBible.Characters {
		if !confirmedCharacter(character) {
			continue
		}
		for _, name := range append([]string{character.Name}, character.Aliases...) {
			key := strings.ToLower(strings.TrimSpace(name))
			if _, taken := ctx.roster[key]; key != "" && !taken {
				ctx.roster[key] = character
			}
		}
	}
	return ctx
}

func factLess(a, b types.Fact) bool {
	if a.ChapterIndex != b.ChapterIndex {
		return a.ChapterIndex < b.ChapterIndex
	}
	if a.StartOffset != b.StartOffset {
		return a.StartOffset < b.StartOffset
	}
	return a.ID < b.ID
}

// sceneOf buckets a fact by the scene breaks before it in its chapter.
func (ctx *ledgerContext) sceneOf(fact types.Fact) int {
	return sort.SearchInts(ctx.breaks[fact.ChapterIndex], fact.StartOffset)
}

func (ctx *ledgerContext) sceneKey(fact types.Fact) string {
	return strconv.Itoa(fact.ChapterIndex) + "\x00" + strconv.Itoa(ctx.sceneOf(fact))
}

// character resolves a subject display name to a confirmed character.
func (ctx *ledgerContext) character(name string) (types.Character, bool) {
	character, ok := ctx.roster[strings.ToLower(strings.TrimSpace(name))]
	return character, ok
}

// characterRefs maps subject names onto a signal's character IDs and names,
// dropping subjects that resolve to no confirmed character.
func (ctx *ledgerContext) characterRefs(names []string) (ids, display []string) {
	seen := map[string]bool{}
	for _, name := range names {
		if character, ok := ctx.character(name); ok && !seen[character.ID] {
			seen[character.ID] = true
			ids = append(ids, character.ID)
			display = append(display, name)
		}
	}
	return ids, display
}

// factSource builds the navigable source for one fact, slicing its span from
// the chapter's analysis plaintext.
func (ctx *ledgerContext) factSource(fact types.Fact) types.ContinuitySource {
	source := types.ContinuitySource{EvidenceID: fact.ID, ChapterIndex: fact.ChapterIndex, ChapterTitle: "Chapter " + strconv.Itoa(fact.ChapterIndex+1), Section: "body", ParagraphIndex: fact.ParagraphIndex, StartOffset: fact.StartOffset}
	if fact.ChapterIndex < 0 || fact.ChapterIndex >= len(ctx.chapters) {
		return source
	}
	chapter := ctx.chapters[fact.ChapterIndex]
	source.ChapterID = chapter.ID
	if chapter.Title != "" {
		source.ChapterTitle = chapter.Title
	}
	source.Section, source.SectionIndex = ctx.sectionOf(fact.ChapterIndex)
	text, ok := ctx.stripped[fact.ChapterIndex]
	if !ok {
		text = plaintext.StripHTMLForAnalysis(chapter.Content)
		ctx.stripped[fact.ChapterIndex] = text
	}
	start, end := fact.StartOffset, fact.EndOffset
	if start < 0 {
		start = 0
	}
	if end > len(text) {
		end = len(text)
	}
	if start < end {
		source.Text = text[start:end]
	}
	return source
}

// chapterLabel names a chapter the way the writer counts: body chapters by
// ordinal, front and back matter by their titles.
func (ctx *ledgerContext) chapterLabel(chapterIndex int) string {
	section, local := ctx.sectionOf(chapterIndex)
	if section != "body" && chapterIndex >= 0 && chapterIndex < len(ctx.chapters) && ctx.chapters[chapterIndex].Title != "" {
		return "\u201c" + ctx.chapters[chapterIndex].Title + "\u201d"
	}
	return "chapter " + strconv.Itoa(local+1)
}

// sectionOf maps a global chapter index back to its section and local index.
func (ctx *ledgerContext) sectionOf(chapterIndex int) (string, int) {
	switch {
	case chapterIndex < ctx.frontLen:
		return "front_matter", chapterIndex
	case chapterIndex < ctx.frontLen+ctx.bodyLen:
		return "body", chapterIndex - ctx.frontLen
	default:
		return "back_matter", chapterIndex - ctx.frontLen - ctx.bodyLen
	}
}

// presenceByScene lists the distinct subjects holding presence facts in each
// scene, in reading order.
func (ctx *ledgerContext) presenceByScene() map[string][]string {
	return ctx.subjectsByScene(sceneParticipant)
}

// rawPresenceByScene lists every subject holding any presence fact per scene,
// the loose set speaks-while-absent checks against — being mentioned is
// enough to not be "absent".
func (ctx *ledgerContext) rawPresenceByScene() map[string][]string {
	return ctx.subjectsByScene(func(fact types.Fact) bool {
		return strings.HasPrefix(fact.Type, "presence.")
	})
}

func (ctx *ledgerContext) subjectsByScene(keep func(types.Fact) bool) map[string][]string {
	result := map[string][]string{}
	seen := map[string]bool{}
	for _, fact := range ctx.facts {
		if !keep(fact) || len(fact.SubjectNames) == 0 {
			continue
		}
		key := ctx.sceneKey(fact)
		dedupe := key + "\x00" + strings.ToLower(fact.SubjectNames[0])
		if seen[dedupe] {
			continue
		}
		seen[dedupe] = true
		result[key] = append(result[key], fact.SubjectNames[0])
	}
	return result
}

// sceneParticipant reports whether a fact proves its subject takes part in
// the scene: entering, leaving, or speaking. A bare narration mention can be
// recollection of someone far away — being talked about is not being there.
func sceneParticipant(fact types.Fact) bool {
	switch fact.Type {
	case "presence.enter", "presence.exit":
		return true
	case "presence.mention":
		// A speaker credit proves presence only when the attribution bound
		// it; a continuation chain seeded by an alternation guess must not
		// manufacture its own participant.
		return fact.Qualifier == "speaker" && ledgerBindingTiers[strings.TrimPrefix(fact.Producer, "attribution:")]
	case "speech.line":
		// Remembered dialogue keeps its speaker but places nobody here, and
		// a guessed chain is not participation evidence either.
		return fact.Object != "recalled" && (ledgerBindingTiers[fact.Qualifier] || fact.Qualifier == "author")
	}
	return false
}

// presentInScene reports whether a subject (or the character it resolves to)
// holds any presence fact in the scene.
func (ctx *ledgerContext) presentInScene(present []string, subject, characterID string) bool {
	for _, name := range present {
		if strings.EqualFold(name, subject) {
			return true
		}
		if character, ok := ctx.character(name); ok && character.ID == characterID {
			return true
		}
	}
	return false
}

// conversationWindow is how many paragraphs away a participant still counts
// as part of the conversation around a line; a chapter without scene breaks
// is one formal scene, but a speaker forty paragraphs off is not a candidate.
const conversationWindow = 6

func ambiguousDialogueSignals(ctx *ledgerContext) []types.ContinuitySignal {
	type participation struct {
		name  string
		block int
	}
	bySceneLocal := map[string][]participation{}
	for _, fact := range ctx.facts {
		if !sceneParticipant(fact) || len(fact.SubjectNames) == 0 {
			continue
		}
		key := ctx.sceneKey(fact)
		bySceneLocal[key] = append(bySceneLocal[key], participation{name: fact.SubjectNames[0], block: fact.ParagraphIndex})
	}
	nearby := func(fact types.Fact) []string {
		var names []string
		seen := map[string]bool{}
		for _, p := range bySceneLocal[ctx.sceneKey(fact)] {
			key := strings.ToLower(p.name)
			if seen[key] || p.block < fact.ParagraphIndex-conversationWindow || p.block > fact.ParagraphIndex+conversationWindow {
				continue
			}
			seen[key] = true
			names = append(names, p.name)
		}
		return names
	}
	// Binding spoken lines per scene: a weak guess naming a speaker who
	// audibly holds the floor nearby is the conversational trail doing its
	// job, not ambiguity worth a review question.
	bySceneSpeech := map[string][]participation{}
	for _, fact := range ctx.facts {
		if fact.Type != "speech.line" || fact.Object == "recalled" || len(fact.SubjectNames) == 0 {
			continue
		}
		tier := strings.TrimPrefix(fact.Producer, "attribution:")
		if !ledgerBindingTiers[tier] && fact.Qualifier != "author" {
			continue
		}
		key := ctx.sceneKey(fact)
		bySceneSpeech[key] = append(bySceneSpeech[key], participation{name: fact.SubjectNames[0], block: fact.ParagraphIndex})
	}
	corroborated := func(fact types.Fact) bool {
		if len(fact.SubjectNames) == 0 {
			return false
		}
		guess := strings.ToLower(fact.SubjectNames[0])
		for _, p := range bySceneSpeech[ctx.sceneKey(fact)] {
			if strings.ToLower(p.name) == guess &&
				p.block >= fact.ParagraphIndex-conversationWindow && p.block <= fact.ParagraphIndex+conversationWindow {
				return true
			}
		}
		return false
	}
	var result []types.ContinuitySignal
	for _, fact := range ctx.facts {
		if fact.Type != "speech.unattributed" && !(fact.Type == "speech.line" && fact.Qualifier == "alternation") {
			continue
		}
		if fact.Object == "recalled" {
			continue
		}
		if corroborated(fact) {
			continue
		}
		candidates := nearby(fact)
		if len(candidates) < 3 {
			continue
		}
		ids, names := ctx.characterRefs(candidates)
		title := "Ambiguous speaker; candidates: " + strings.Join(candidates, ", ")
		detail := fmt.Sprintf("This line in %s carries no binding attribution, and %d characters take part in its scene. Review which of them speaks it.", ctx.chapterLabel(fact.ChapterIndex), len(candidates))
		result = append(result, signal("ambiguous-dialogue", "dialogue", "review", title, detail, ids, names, []types.ContinuitySource{ctx.factSource(fact)}, .7))
	}
	return result
}

func ageConflictSignals(ctx *ledgerContext) []types.ContinuitySignal {
	cues := ctx.backwardCues()
	byCharacter := map[string][]types.Fact{}
	nameOf := map[string]string{}
	order := []string{}
	for _, fact := range ctx.facts {
		if fact.Type != "attr.claim" || fact.Qualifier != "age" || len(fact.SubjectNames) == 0 {
			continue
		}
		character, ok := ctx.character(fact.SubjectNames[0])
		if !ok {
			continue
		}
		if _, known := byCharacter[character.ID]; !known {
			order = append(order, character.ID)
			nameOf[character.ID] = character.Name
		}
		byCharacter[character.ID] = append(byCharacter[character.ID], fact)
	}
	var result []types.ContinuitySignal
	for _, id := range order {
		facts := byCharacter[id]
		seen := map[string]bool{}
		for i := 0; i < len(facts); i++ {
			ageI, okI := leadingAge(facts[i].Object)
			if !okI {
				continue
			}
			for j := i + 1; j < len(facts); j++ {
				ageJ, okJ := leadingAge(facts[j].Object)
				if !okJ || ageJ == ageI {
					continue
				}
				// A backward-time cue between the claims suggests a flashback,
				// so the comparison stays silent.
				if cueBetween(cues, facts[i], facts[j]) {
					break
				}
				low, high := ageI, ageJ
				if low > high {
					low, high = high, low
				}
				key := strconv.Itoa(low) + "\x00" + strconv.Itoa(high)
				if !seen[key] {
					seen[key] = true
					title := fmt.Sprintf("%s is %d in %s and %d in %s", nameOf[id], ageI, ctx.chapterLabel(facts[i].ChapterIndex), ageJ, ctx.chapterLabel(facts[j].ChapterIndex))
					detail := "Two age claims for the same character disagree, with no indexed time reference between them suggesting a flashback. If the story has not moved years forward or back, the ages may need reconciliation."
					result = append(result, signal("age-conflict", "facts", "review", title, detail, []string{id}, []string{nameOf[id]}, []types.ContinuitySource{ctx.factSource(facts[i]), ctx.factSource(facts[j])}, .85))
				}
				break
			}
		}
	}
	return result
}

// backwardCues collects the time facts whose object carries a backward-time
// word, as reading-order positions.
func (ctx *ledgerContext) backwardCues() []types.Fact {
	var cues []types.Fact
	for _, fact := range ctx.facts {
		if fact.Type != "time.relative" && fact.Type != "time.daypart" {
			continue
		}
		for _, word := range strings.Fields(strings.ToLower(fact.Object)) {
			if backwardTimeCues[strings.Trim(word, ".,;:!?")] {
				cues = append(cues, fact)
				break
			}
		}
	}
	return cues
}

// cueBetween reports whether any backward-time cue sits strictly between two
// facts in reading order.
func cueBetween(cues []types.Fact, a, b types.Fact) bool {
	for _, cue := range cues {
		if factLess(a, cue) && factLess(cue, b) {
			return true
		}
	}
	return false
}

func leadingAge(object string) (int, bool) {
	match := ledgerAgeRe.FindStringSubmatch(object)
	if match == nil {
		return 0, false
	}
	value, err := strconv.Atoi(match[1])
	return value, err == nil
}

func speaksWhileAbsentSignals(ctx *ledgerContext) []types.ContinuitySignal {
	present := ctx.rawPresenceByScene()
	var result []types.ContinuitySignal
	seen := map[string]bool{}
	for _, fact := range ctx.facts {
		if fact.Type != "speech.line" || !ledgerBindingTiers[fact.Qualifier] || len(fact.SubjectNames) == 0 {
			continue
		}
		subject := fact.SubjectNames[0]
		character, ok := ctx.character(subject)
		if !ok {
			continue
		}
		key := ctx.sceneKey(fact)
		scenePresent := present[key]
		// A scene with no presence facts at all may simply have silent
		// presence tracking, so it proves nothing.
		if len(scenePresent) == 0 || ctx.presentInScene(scenePresent, subject, character.ID) {
			continue
		}
		if seen[key+"\x00"+character.ID] {
			continue
		}
		seen[key+"\x00"+character.ID] = true
		title := subject + " speaks in a scene with no record of them present"
		detail := fmt.Sprintf("A tagged line in %s is attributed to %s, but no presence fact places them in that scene. Presence tracking can miss a quiet entrance, so this is an observation rather than a conflict.", ctx.chapterLabel(fact.ChapterIndex), subject)
		result = append(result, signal("speaks-while-absent", "characters", "info", title, detail, []string{character.ID}, []string{subject}, []types.ContinuitySource{ctx.factSource(fact)}, .6))
	}
	return result
}

func injuryConflictSignals(ctx *ledgerContext) []types.ContinuitySignal {
	byCharacter := map[string][]types.Fact{}
	nameOf := map[string]string{}
	order := []string{}
	for _, fact := range ctx.facts {
		if fact.Type != "attr.claim" || fact.Qualifier != "injury" || len(fact.SubjectNames) == 0 {
			continue
		}
		character, ok := ctx.character(fact.SubjectNames[0])
		if !ok {
			continue
		}
		if _, known := byCharacter[character.ID]; !known {
			order = append(order, character.ID)
			nameOf[character.ID] = character.Name
		}
		byCharacter[character.ID] = append(byCharacter[character.ID], fact)
	}
	var result []types.ContinuitySignal
	for _, id := range order {
		facts := byCharacter[id]
		seen := map[string]bool{}
		for i := 0; i < len(facts); i++ {
			sideI, partI := splitInjury(facts[i].Object)
			if sideI == "" || partI == "" {
				continue
			}
			for j := i + 1; j < len(facts); j++ {
				sideJ, partJ := splitInjury(facts[j].Object)
				if sideJ == "" || partJ != partI || sideJ == sideI {
					continue
				}
				if !seen[partI] {
					seen[partI] = true
					title := fmt.Sprintf("%s's %s is %s in %s and %s in %s", nameOf[id], partI, sideI, ctx.chapterLabel(facts[i].ChapterIndex), sideJ, ctx.chapterLabel(facts[j].ChapterIndex))
					detail := "Two injury claims name the same body part on opposite sides. If the character was not hurt twice, the side may need reconciliation."
					result = append(result, signal("injury-conflict", "facts", "review", title, detail, []string{id}, []string{nameOf[id]}, []types.ContinuitySource{ctx.factSource(facts[i]), ctx.factSource(facts[j])}, .85))
				}
				break
			}
		}
	}
	return result
}

// splitInjury re-splits an injury object into its side word and body part.
func splitInjury(object string) (side, part string) {
	fields := strings.Fields(strings.ToLower(object))
	if len(fields) >= 2 && (fields[0] == "left" || fields[0] == "right") {
		return fields[0], strings.Join(fields[1:], " ")
	}
	return "", strings.Join(fields, " ")
}

func detailConflictSignals(ctx *ledgerContext) []types.ContinuitySignal {
	bySubject := map[string][]types.Fact{}
	nameOf := map[string]string{}
	order := []string{}
	for _, fact := range ctx.facts {
		if fact.Type != "entity.detail" || len(fact.SubjectNames) == 0 || fact.Object == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(fact.SubjectNames[0]))
		if _, known := bySubject[key]; !known {
			order = append(order, key)
			nameOf[key] = fact.SubjectNames[0]
		}
		bySubject[key] = append(bySubject[key], fact)
	}
	var result []types.ContinuitySignal
	for _, key := range order {
		facts := bySubject[key]
		seen := map[string]bool{}
		for i := 0; i < len(facts); i++ {
			modifierI, headI, okI := detailParts(facts[i].Object)
			if !okI {
				continue
			}
			for j := i + 1; j < len(facts); j++ {
				modifierJ, headJ, okJ := detailParts(facts[j].Object)
				if !okJ || headJ != headI || detailModifiers[modifierJ] == detailModifiers[modifierI] {
					continue
				}
				if !seen[headI] {
					seen[headI] = true
					ids, names := ctx.characterRefs([]string{nameOf[key]})
					title := fmt.Sprintf("%s's %s is %s in %s and %s in %s", nameOf[key], headI, modifierI, ctx.chapterLabel(facts[i].ChapterIndex), modifierJ, ctx.chapterLabel(facts[j].ChapterIndex))
					detail := "Two descriptions of the same feature start from different colors or materials. If the place was not rebuilt or repainted, the details may need reconciliation."
					result = append(result, signal("detail-conflict", "facts", "review", title, detail, ids, names, []types.ContinuitySource{ctx.factSource(facts[i]), ctx.factSource(facts[j])}, .75))
				}
				break
			}
		}
	}
	return result
}

// detailParts splits a descriptor into its leading modifier and the FULL
// remaining tail, so two different features sharing a last word ("front
// door" vs "cellar door") never compare as one.
func detailParts(object string) (modifier, head string, ok bool) {
	fields := strings.Fields(strings.ToLower(object))
	if len(fields) < 2 {
		return "", "", false
	}
	modifier = strings.Trim(fields[0], ".,;:!?")
	if detailModifiers[modifier] == "" {
		return "", "", false
	}
	tail := make([]string, 0, len(fields)-1)
	for _, field := range fields[1:] {
		if field = strings.Trim(field, ".,;:!?"); field != "" {
			tail = append(tail, field)
		}
	}
	head = strings.Join(tail, " ")
	if head == "" {
		return "", "", false
	}
	return modifier, head, true
}

func formerNameSignals(ctx *ledgerContext) []types.ContinuitySignal {
	var result []types.ContinuitySignal
	seen := map[string]bool{}
	for _, alias := range ctx.facts {
		if alias.Type != "entity.alias" || alias.Qualifier != "former-name" || alias.Object == "" || len(alias.SubjectNames) == 0 {
			continue
		}
		former := strings.ToLower(strings.TrimSpace(alias.Object))
		key := strings.ToLower(strings.TrimSpace(alias.SubjectNames[0])) + "\x00" + former
		if seen[key] {
			continue
		}
		for _, later := range ctx.facts {
			if later.ChapterIndex <= alias.ChapterIndex || !usesFormerName(later, former) {
				continue
			}
			seen[key] = true
			title := fmt.Sprintf("%s is still called %s after the rename", alias.SubjectNames[0], alias.Object)
			detail := fmt.Sprintf("The rename appears in %s, but %s still uses %s for %s. A character using the old name can be deliberate, so this is only an observation.", ctx.chapterLabel(alias.ChapterIndex), ctx.chapterLabel(later.ChapterIndex), alias.Object, alias.SubjectNames[0])
			result = append(result, signal("former-name", "facts", "info", title, detail, nil, nil, []types.ContinuitySource{ctx.factSource(alias), ctx.factSource(later)}, .6))
			break
		}
	}
	return result
}

// usesFormerName reports whether a fact refers to an entity by the former
// name: a location fact names places in its object, entity facts in subjects.
func usesFormerName(fact types.Fact, former string) bool {
	if fact.Type == "setting.location" {
		return strings.ToLower(strings.TrimSpace(fact.Object)) == former
	}
	// An alias fact describes naming itself — a rename back is not a use.
	if fact.Type == "entity.alias" || !strings.HasPrefix(fact.Type, "entity.") {
		return false
	}
	for _, name := range fact.SubjectNames {
		if strings.ToLower(strings.TrimSpace(name)) == former {
			return true
		}
	}
	return false
}

// nameFormClass returns the strongest name.form classification the ledger
// proves for a character, or "" when the ledger has nothing to say.
func nameFormClass(book types.BookData, character types.Character) string {
	if book.Analysis.Plotwalk == nil {
		return ""
	}
	names := map[string]bool{strings.ToLower(strings.TrimSpace(character.Name)): true}
	for _, alias := range character.Aliases {
		names[strings.ToLower(strings.TrimSpace(alias))] = true
	}
	rank := map[string]int{"full": 3, "surname": 2, "given-presumed": 1}
	best := ""
	for _, fact := range book.Analysis.Plotwalk.Facts {
		if fact.Type != "name.form" || len(fact.SubjectNames) == 0 {
			continue
		}
		if !names[strings.ToLower(strings.TrimSpace(fact.SubjectNames[0]))] {
			continue
		}
		if rank[fact.Qualifier] > rank[best] {
			best = fact.Qualifier
		}
	}
	return best
}

// missingNameWording picks the missing-given-name title and detail, letting a
// proven name.form classification correct the default claim; an empty title
// means the ledger proves a full name and no signal should be raised.
func missingNameWording(book types.BookData, character types.Character) (title, detail string) {
	switch nameFormClass(book, character) {
	case "full":
		return "", ""
	case "surname":
		return character.Name + " is known only by title and surname",
			fmt.Sprintf("%s appears %d times, and the name is used with an honorific, so it reads as a title plus surname with no established given name. This may be intentional; review where a fuller identity would naturally appear.", character.Name, character.MentionCount)
	case "given-presumed":
		return character.Name + " is known only by a given name",
			fmt.Sprintf("%s appears %d times, and every accepted form reads as a bare given name with no established surname. This may be intentional; review where a fuller identity would naturally appear.", character.Name, character.MentionCount)
	}
	return character.Name + " has no established given name",
		fmt.Sprintf("%s appears %d times, but every accepted name form is still a single name or title plus surname. This may be intentional; review where a fuller identity would naturally appear.", character.Name, character.MentionCount)
}
