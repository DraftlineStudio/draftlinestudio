package plotwalk

import (
	"strings"
	"testing"

	"draftline/internal/dialogue"
)

func TestSceneBreakFacts(t *testing.T) {
	text := "Mara waited by the kiln.\n\n* * *\n\nQuill arrived with the cart."
	breaks := factsOfType(extract(t, text), "scene.break")
	if len(breaks) != 1 {
		t.Fatalf("got %d scene breaks, want 1", len(breaks))
	}
}

func TestSpeechLineAndUnattributed(t *testing.T) {
	text := "Mara circled the kiln.\n\n" +
		"“The clay is cracked,” Mara said.\n\n" +
		"“All of it?”"
	facts := extract(t, text)
	lines := factsOfType(facts, "speech.line")
	if len(lines) != 1 || firstSubject(lines[0]) != "Mara" || lines[0].Qualifier != "tag" {
		t.Fatalf("speech.line wrong: %+v", lines)
	}
	open := factsOfType(facts, "speech.unattributed")
	if len(open) != 1 {
		t.Fatalf("got %d unattributed speech facts, want 1", len(open))
	}
	if open[0].Confidence >= .5 {
		t.Fatalf("unattributed speech carries confidence %v", open[0].Confidence)
	}
}

func TestPresenceEnterSubjectBeforeCueOnly(t *testing.T) {
	text := "Mara stepped into Quill's workshop."
	facts := extract(t, text)
	enters := factsOfType(facts, "presence.enter")
	if len(enters) != 1 || firstSubject(enters[0]) != "Mara" {
		t.Fatalf("enter facts: %+v", enters)
	}
	mentions := factsOfType(facts, "presence.mention")
	if len(mentions) != 1 || firstSubject(mentions[0]) != "Quill" || mentions[0].Qualifier != "possessive" {
		t.Fatalf("mention facts: %+v", mentions)
	}
}

func TestPresenceQuotedNameIsNotPresence(t *testing.T) {
	text := "“Keller would hate this place,” Mara said."
	facts := extract(t, text)
	for _, fact := range factsOfType(facts, "presence.mention") {
		if firstSubject(fact) == "Keller" {
			t.Fatalf("a name inside quotation produced presence: %+v", fact)
		}
	}
}

func TestPresenceSpeakerIsPresent(t *testing.T) {
	// Speaking places a character on the page, whether the tag named them
	// (roster mention) or only attribution knows them (speaker fallback).
	text := "“Hand me the ledger,” Quill said."
	mentions := factsOfType(extract(t, text), "presence.mention")
	found := false
	for _, fact := range mentions {
		if firstSubject(fact) == "Quill" {
			found = true
		}
	}
	if !found {
		t.Fatalf("speaker never became present: %+v", mentions)
	}
}

func TestPresenceExit(t *testing.T) {
	text := "Mara stormed out of the workshop."
	exits := factsOfType(extract(t, text), "presence.exit")
	if len(exits) != 1 || firstSubject(exits[0]) != "Mara" {
		t.Fatalf("exit facts: %+v", exits)
	}
}

func TestPresenceResetsAtSceneBreak(t *testing.T) {
	text := "Mara waited.\n\n* * *\n\nMara waited again."
	mentions := factsOfType(extract(t, text), "presence.mention")
	if len(mentions) != 2 {
		t.Fatalf("got %d mentions across scenes, want one per scene: %+v", len(mentions), mentions)
	}
}

func TestLocationFacts(t *testing.T) {
	text := "Mara sat alone in the interrogation room. The room smelled of bleach, and in the interrogation room nothing moved."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "interrogation room" {
		t.Fatalf("location facts: %+v", facts)
	}
}

func TestLocationPossessive(t *testing.T) {
	text := "Mara stepped into Quill's workshop."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "Quill's workshop" {
		t.Fatalf("location facts: %+v", facts)
	}
}

func TestLocationSpokenBindsToSpeaker(t *testing.T) {
	text := "“Meet me at the old mill,” Mara said."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || firstSubject(facts[0]) != "Mara" || facts[0].Object != "old mill" {
		t.Fatalf("location facts: %+v", facts)
	}
}

func TestLocationProperNoun(t *testing.T) {
	text := "They met at Vinnie's for lunch, then walked into The Rusty Anchor."
	facts := factsOfType(extract(t, text), "setting.location")
	objects := map[string]bool{}
	for _, fact := range facts {
		if fact.Qualifier != "proper" {
			t.Fatalf("proper place missing qualifier: %+v", fact)
		}
		objects[fact.Object] = true
	}
	if !objects["Vinnie's"] || !objects["The Rusty Anchor"] {
		t.Fatalf("proper places: %+v", facts)
	}
}

func TestLocationProperStoplist(t *testing.T) {
	text := "The trial resumed in March. He prayed in English at Christmas."
	if facts := factsOfType(extract(t, text), "setting.location"); len(facts) != 0 {
		t.Fatalf("calendar and language words became places: %+v", facts)
	}
}

func TestLocationBareRosterNameIsNotAPlace(t *testing.T) {
	text := "She glared at Mara."
	if facts := factsOfType(extract(t, text), "setting.location"); len(facts) != 0 {
		t.Fatalf("a character after a preposition became a place: %+v", facts)
	}
}

func TestLocationRosterPossessiveIsAPlace(t *testing.T) {
	text := "They met at Mara's after dark."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "Mara's" {
		t.Fatalf("possessive place facts: %+v", facts)
	}
}

func TestLocationRosterPossessiveProperPlace(t *testing.T) {
	text := "They met at Mara's Coat Store on the corner."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "Mara's Coat Store" {
		t.Fatalf("capitalized possessive place facts: %+v", facts)
	}
}

func TestLocationPossessiveObjectIsNotAPlace(t *testing.T) {
	text := "He found the note in Mara's coat. She left the ticket at O'Callaghan's coat check window."
	if facts := factsOfType(extract(t, text), "setting.location"); len(facts) != 0 {
		t.Fatalf("a possessed object became a place: %+v", facts)
	}
}

func TestLocationPossessiveTailExtends(t *testing.T) {
	text := "She waited at Halloran's back room until close."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "Halloran's back room" {
		t.Fatalf("governed place phrase not extended: %+v", facts)
	}
}

func TestLocationPredication(t *testing.T) {
	text := "Marlowe's sat just off the square in an old timber building."
	facts := factsOfType(extract(t, text), "setting.location")
	objects := map[string]bool{}
	for _, fact := range facts {
		objects[fact.Object] = true
	}
	if !objects["Marlowe's"] {
		t.Fatalf("predicated place missed: %+v", facts)
	}
}

func TestLocationPredicationNeedsPossessiveOrNER(t *testing.T) {
	// A bare capitalized subject sitting somewhere is a person; Mara is in
	// the roster and an unknown lone name has no endorsement.
	text := "Mara sat just off the square near the gate."
	for _, fact := range factsOfType(extract(t, text), "setting.location") {
		if fact.Object == "Mara" {
			t.Fatalf("a sitting character became a place: %+v", fact)
		}
	}
}

func TestLocationMotionTo(t *testing.T) {
	text := "They went to the station, then walked to Halvorsen's."
	facts := factsOfType(extract(t, text), "setting.location")
	objects := map[string]bool{}
	for _, fact := range facts {
		objects[fact.Object] = true
	}
	if len(facts) != 2 || !objects["station"] || !objects["Halvorsen's"] {
		t.Fatalf("motion-verb to places: %+v", facts)
	}
}

func TestLocationBareToIsNotLocative(t *testing.T) {
	text := "Mara talked to Tobin, then gave the key to Halvorsen before dark."
	if facts := factsOfType(extract(t, text), "setting.location"); len(facts) != 0 {
		t.Fatalf("speech or transfer 'to' became a place: %+v", facts)
	}
}

func TestLocationCanonResolvesLaterScene(t *testing.T) {
	text := "They slipped into Halvorsen's before midnight.\n\n* * *\n\nHalvorsen's came next on the list."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 2 {
		t.Fatalf("want the proven place plus its later reference: %+v", facts)
	}
	if facts[1].Qualifier != "reference" || facts[1].Producer != "canon:place" || facts[1].Object != "Halvorsen's" {
		t.Fatalf("canon reference: %+v", facts[1])
	}
}

func TestLocationCanonLicensesGovernedPossessive(t *testing.T) {
	text := "They met at Halvorsen's after dark.\n\n* * *\n\nShe left the ticket at Halvorsen's coat check window."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 2 || facts[1].Qualifier != "reference" || facts[1].Object != "Halvorsen's" {
		t.Fatalf("canon did not license the governed possessive: %+v", facts)
	}
}

func TestLocationCanonSkipsRosterPossessive(t *testing.T) {
	text := "They met at Mara's after dark.\n\n* * *\n\nHe found the note in Mara's coat."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "Mara's" {
		t.Fatalf("a character's belongings became a canon place: %+v", facts)
	}
}

func TestLocationKnownPlacesResolveReferences(t *testing.T) {
	text := "RocBar came next on the list."
	input := ChapterInput{Text: text, KnownPlaces: []string{"RocBar"}}
	facts := factsOfType(ExtractChapter(input, testRoster()), "setting.location")
	if len(facts) != 1 || facts[0].Qualifier != "reference" || facts[0].Producer != "canon:place" {
		t.Fatalf("book-level canon reference: %+v", facts)
	}
}

func TestEntityKindFromCopularAnaphora(t *testing.T) {
	text := "The Gilded Fern came next on the walk. It was a cramped tavern with sawdust floors."
	facts := extract(t, text)
	kinds := factsOfType(facts, "entity.kind")
	if len(kinds) != 1 || firstSubject(kinds[0]) != "The Gilded Fern" || kinds[0].Object != "tavern" {
		t.Fatalf("copular kind: %+v", kinds)
	}
	details := map[string]bool{}
	for _, fact := range factsOfType(facts, "entity.detail") {
		details[fact.Object] = true
	}
	if !details["cramped tavern"] || !details["sawdust floors"] {
		t.Fatalf("copular details: %+v", factsOfType(facts, "entity.detail"))
	}
	refs := factsOfType(facts, "setting.location")
	if len(refs) != 1 || refs[0].Qualifier != "reference" || refs[0].Object != "The Gilded Fern" {
		t.Fatalf("kind did not canonize the entity: %+v", refs)
	}
}

func TestEntityKindAbstractComplementStaysSilent(t *testing.T) {
	text := "The Gilded Fern came next. It was a mistake to go inside. It was a long car ride home."
	facts := extract(t, text)
	if kinds := factsOfType(facts, "entity.kind"); len(kinds) != 0 {
		t.Fatalf("abstract complements produced kinds: %+v", kinds)
	}
}

func TestEntityKindNeedsFocus(t *testing.T) {
	text := "It was a grim tavern with peeling paint."
	facts := extract(t, text)
	if kinds := factsOfType(facts, "entity.kind"); len(kinds) != 0 {
		t.Fatalf("a copular with no focus produced a kind: %+v", kinds)
	}
}

func TestEntityDetailFromPredication(t *testing.T) {
	text := "Marlowe's sat just off the square in an old timber building, blue awning over the door."
	details := map[string]string{}
	for _, fact := range factsOfType(extract(t, text), "entity.detail") {
		details[fact.Object] = firstSubject(fact)
	}
	if details["old timber building"] != "Marlowe's" || details["blue awning over the door"] != "Marlowe's" {
		t.Fatalf("predication details: %+v", details)
	}
}

func TestEntityAliasFormerName(t *testing.T) {
	text := "The Gilded Fern came next. It was a loud tavern. They used to be called the Brass Kettle before the fire."
	aliases := factsOfType(extract(t, text), "entity.alias")
	if len(aliases) != 1 || aliases[0].Object != "Brass Kettle" || firstSubject(aliases[0]) != "The Gilded Fern" {
		t.Fatalf("former name: %+v", aliases)
	}
}

func TestEntityFocusClearsAtParagraph(t *testing.T) {
	text := "The Gilded Fern came next on the walk.\n\nIt was a cramped tavern with sawdust floors."
	if kinds := factsOfType(extract(t, text), "entity.kind"); len(kinds) != 0 {
		t.Fatalf("focus crossed a paragraph: %+v", kinds)
	}
}

func TestLocationOfPhrase(t *testing.T) {
	text := "Mara waited on the corner of Ashwick until the lamps came on."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "Ashwick" {
		t.Fatalf("of-phrase place: %+v", facts)
	}
}

func TestLocationPredicationStateAdjective(t *testing.T) {
	text := "Harlow's Pie Stand sat dark beside it at that hour, windows papered over."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "Harlow's Pie Stand" {
		t.Fatalf("state-adjective predication: %+v", facts)
	}
}

func TestLocationBetweenCoordination(t *testing.T) {
	text := "They parked between JoKo's and The Brass Ox."
	facts := factsOfType(extract(t, text), "setting.location")
	objects := map[string]bool{}
	for _, fact := range facts {
		objects[fact.Object] = true
	}
	if !objects["JoKo's"] || !objects["The Brass Ox"] {
		t.Fatalf("coordinated places: %+v", facts)
	}
}

func TestLocationCompoundNoun(t *testing.T) {
	text := "The shop shouldn't have worked in a bar district."
	facts := factsOfType(extract(t, text), "setting.location")
	if len(facts) != 1 || facts[0].Object != "bar district" {
		t.Fatalf("compound place noun: %+v", facts)
	}
}

func TestEntityKindOneOfThose(t *testing.T) {
	text := "The Brass Ox came next. It was one of those velvet lounge concepts focused on quiet."
	kinds := factsOfType(extract(t, text), "entity.kind")
	if len(kinds) != 1 || kinds[0].Object != "lounge" || firstSubject(kinds[0]) != "The Brass Ox" {
		t.Fatalf("one-of-those copular kind: %+v", kinds)
	}
}

func TestEntityAliasSelfStyled(t *testing.T) {
	text := "The Brass Ox came next. “Oxhouse Cantina,” they called themselves."
	aliases := factsOfType(extract(t, text), "entity.alias")
	if len(aliases) != 1 || aliases[0].Object != "Oxhouse Cantina" || aliases[0].Qualifier != "self-styled" {
		t.Fatalf("self-styled alias: %+v", aliases)
	}
	if firstSubject(aliases[0]) != "The Brass Ox" {
		t.Fatalf("self-styled alias subject: %+v", aliases[0])
	}
}

func TestEntityOwnedFeatureDetails(t *testing.T) {
	text := "They parked between JoKo's and The Brass Ox. Ox's cedar planter boxes lined the walk in front of a weathered tin facade."
	details := map[string]string{}
	for _, fact := range factsOfType(extract(t, text), "entity.detail") {
		details[fact.Object] = firstSubject(fact)
	}
	if details["cedar planter boxes"] != "The Brass Ox" || details["weathered tin facade"] != "The Brass Ox" {
		t.Fatalf("owned-feature details: %+v", details)
	}
}

func TestLocationCanonShortVariant(t *testing.T) {
	text := "They parked between JoKo's and The Brass Fox.\n\n* * *\n\nFox's doorway reeked of fryer oil all the same."
	variants := 0
	for _, fact := range factsOfType(extract(t, text), "setting.location") {
		if fact.Qualifier == "reference" && fact.Object == "The Brass Fox" {
			variants++
		}
	}
	if variants != 1 {
		t.Fatalf("short possessive variant did not resolve to canon: %d references", variants)
	}
}

func TestEntityFocusSwitchesOnMistaggedBrandName(t *testing.T) {
	// The POS tagger calls LoopBar a verb in this context; the camel-case
	// shape must carry the focus switch anyway, or the second copular binds
	// its facts to the first entity.
	text := "Harlow's stood at the end of a narrow granite lane. It was a Welsh tavern, open since before anyone could say. LoopBar came next. It was a loud dancehall concept with mirrored walls."
	kinds := map[string]string{}
	for _, fact := range factsOfType(extract(t, text), "entity.kind") {
		kinds[firstSubject(fact)] = fact.Object
	}
	if kinds["Harlow's"] != "tavern" || kinds["LoopBar"] != "dancehall" {
		t.Fatalf("focus did not switch on the mis-tagged name: %+v", kinds)
	}
}

func TestEntityFragmentDetails(t *testing.T) {
	text := "The Brass Ox came next. Velvet rope out front, doormen in waistcoats even on a weekday."
	details := map[string]string{}
	for _, fact := range factsOfType(extract(t, text), "entity.detail") {
		details[fact.Object] = firstSubject(fact)
	}
	if details["Velvet rope out front"] != "The Brass Ox" || details["doormen in waistcoats even on a weekday"] != "The Brass Ox" {
		t.Fatalf("fragment details: %+v", details)
	}
}

func TestEntityFragmentNeedsFocus(t *testing.T) {
	text := "Velvet rope out front, doormen in waistcoats even on a weekday."
	if details := factsOfType(extract(t, text), "entity.detail"); len(details) != 0 {
		t.Fatalf("a fragment with no focus produced details: %+v", details)
	}
}

func TestEntityFocusIgnoresGovernedPossessiveSubject(t *testing.T) {
	text := "Harlan's knife came next on the bench. It was a cramped tavern with sawdust floors."
	if kinds := factsOfType(extract(t, text), "entity.kind"); len(kinds) != 0 {
		t.Fatalf("a possessed object became a focus entity: %+v", kinds)
	}
}

func TestLocationAbstractPhrasesStaySilent(t *testing.T) {
	text := "Mara sat in the dark, at a loss, in the morning light."
	if facts := factsOfType(extract(t, text), "setting.location"); len(facts) != 0 {
		t.Fatalf("abstract phrases produced locations: %+v", facts)
	}
}

func TestNameFormSurnameViaHonorific(t *testing.T) {
	text := "Sgt Keller signed the manifest. Keller never explained why."
	forms := factsOfType(extract(t, text), "name.form")
	for _, fact := range forms {
		if firstSubject(fact) == "Keller" {
			if fact.Qualifier != "surname" {
				t.Fatalf("Keller classified %q, want surname", fact.Qualifier)
			}
			return
		}
	}
	t.Fatal("no name.form fact for Keller")
}

func TestNameFormGivenPresumed(t *testing.T) {
	text := "Mara signed the manifest."
	forms := factsOfType(extract(t, text), "name.form")
	if len(forms) != 1 || forms[0].Qualifier != "given-presumed" {
		t.Fatalf("name.form facts: %+v", forms)
	}
}

func TestTimeFacts(t *testing.T) {
	text := "The bell rang at 6:40 p.m. Two hours later the yard was dark, and by night the gate froze."
	facts := extract(t, text)
	clocks := factsOfType(facts, "time.clock")
	if len(clocks) != 1 || clocks[0].Object != "18:40" {
		t.Fatalf("clock facts: %+v", clocks)
	}
	if relative := factsOfType(facts, "time.relative"); len(relative) != 1 || relative[0].Object != "two hours later" {
		t.Fatalf("relative facts: %+v", relative)
	}
	if dayparts := factsOfType(facts, "time.daypart"); len(dayparts) != 1 || dayparts[0].Object != "night" {
		t.Fatalf("daypart facts: %+v", dayparts)
	}
}

func TestAttributeClaims(t *testing.T) {
	text := "Mara, a 31-year-old wheelwright, had green eyes and was left-handed."
	facts := factsOfType(extract(t, text), "attr.claim")
	byQualifier := map[string]string{}
	for _, fact := range facts {
		if firstSubject(fact) != "Mara" {
			t.Fatalf("claim bound to %q: %+v", firstSubject(fact), fact)
		}
		byQualifier[fact.Qualifier] = fact.Object
	}
	if byQualifier["age"] != "31 years old" || byQualifier["eye-color"] != "green" || byQualifier["handedness"] != "left-handed" {
		t.Fatalf("claims: %+v", byQualifier)
	}
}

func TestAttributeNeedsSoleCharacter(t *testing.T) {
	text := "Mara and Quill compared green eyes."
	if facts := factsOfType(extract(t, text), "attr.claim"); len(facts) != 0 {
		t.Fatalf("two-character sentence still claimed: %+v", facts)
	}
}

func TestInjuryClaim(t *testing.T) {
	text := "The bolt struck Mara in the right shoulder."
	facts := factsOfType(extract(t, text), "attr.claim")
	if len(facts) != 1 || facts[0].Qualifier != "injury" || facts[0].Object != "right shoulder" || firstSubject(facts[0]) != "Mara" {
		t.Fatalf("injury facts: %+v", facts)
	}
}

func TestFirstPersonClaimsBindToSpeaker(t *testing.T) {
	text := "“I'm 33, and I was struck in the left knee once,” Quill said."
	facts := factsOfType(extract(t, text), "attr.claim")
	byQualifier := map[string]string{}
	for _, fact := range facts {
		if firstSubject(fact) != "Quill" {
			t.Fatalf("first-person claim bound to %q", firstSubject(fact))
		}
		if !strings.HasPrefix(fact.Producer, "first-person:") {
			t.Fatalf("producer %q lacks first-person provenance", fact.Producer)
		}
		byQualifier[fact.Qualifier] = fact.Object
	}
	if byQualifier["age"] != "33 years old" || byQualifier["injury"] != "left knee" {
		t.Fatalf("claims: %+v", byQualifier)
	}
}

func TestFirstPersonAgeSkipsUnits(t *testing.T) {
	text := "“I'm 20 minutes out,” Quill said."
	for _, fact := range factsOfType(extract(t, text), "attr.claim") {
		if fact.Qualifier == "age" {
			t.Fatalf("duration read as an age: %+v", fact)
		}
	}
}

func TestFirstPersonNeedsBindingTier(t *testing.T) {
	// The second line resolves by continuation, below the binding bar.
	text := "“I'm 33,” Quill said.\n\n“And I was shot in the left knee.”"
	for _, fact := range factsOfType(extract(t, text), "attr.claim") {
		if fact.Qualifier == "injury" {
			t.Fatalf("weak-tier line still produced a bound claim: %+v", fact)
		}
	}
}

func TestDialectMarkerSubjectIsSpeaker(t *testing.T) {
	text := "“Grab a drink at the bubbler,” Mara said. The bubbler hissed all night."
	facts := factsOfType(extract(t, text), "dialect.marker")
	if len(facts) != 2 {
		t.Fatalf("got %d dialect facts, want 2: %+v", len(facts), facts)
	}
	if firstSubject(facts[0]) != "Mara" {
		t.Fatalf("spoken marker bound to %q", firstSubject(facts[0]))
	}
	if len(facts[1].SubjectNames) != 0 {
		t.Fatalf("narration marker gained a subject: %+v", facts[1])
	}
}

func TestKnowledgeFacts(t *testing.T) {
	text := "Mara learned the ledger was forged. Quill did not know the ledger was forged."
	facts := extract(t, text)
	learned := factsOfType(facts, "knowledge.learned")
	if len(learned) != 1 || firstSubject(learned[0]) != "Mara" || !strings.Contains(learned[0].Object, "ledger") {
		t.Fatalf("learned facts: %+v", learned)
	}
	negative := factsOfType(facts, "knowledge.does_not_know")
	if len(negative) != 1 || firstSubject(negative[0]) != "Quill" {
		t.Fatalf("negated facts: %+v", negative)
	}
}

func TestKnowledgeSharedWithoutActorStaysSilent(t *testing.T) {
	text := "Someone told the whole camp by morning."
	if facts := factsOfType(extract(t, text), "knowledge.shared"); len(facts) != 0 {
		t.Fatalf("actorless share cue produced facts: %+v", facts)
	}
}

func TestKnowledgeFirstPerson(t *testing.T) {
	text := "“I know the ledger was forged,” Mara said."
	facts := factsOfType(extract(t, text), "knowledge.knows")
	if len(facts) != 1 || firstSubject(facts[0]) != "Mara" || facts[0].Qualifier != "first-person" {
		t.Fatalf("first-person knowledge: %+v", facts)
	}
}

func TestGuessRoster(t *testing.T) {
	text := "Mara circled the kiln while Quill watched. The rain soaked Mara anyway.\n\n" +
		"Quill lit the lamp. Sgt Keller knocked twice, and Keller never knocked."
	roster := GuessRoster(text)
	names := map[string]bool{}
	for _, entry := range roster {
		names[entry.Name] = true
	}
	for _, want := range []string{"Mara", "Quill", "Keller"} {
		if !names[want] {
			t.Fatalf("auto-roster missed %s: %+v", want, roster)
		}
	}
	if names["The"] || names["Sgt"] {
		t.Fatalf("auto-roster kept a non-name: %+v", roster)
	}
}

func TestGuessRosterJoinsFullNames(t *testing.T) {
	text := "Tobias Fen counted the crates. Nobody argued with Tobias Fen, and Fen knew it."
	roster := GuessRoster(text)
	if len(roster) != 1 || roster[0].Name != "Tobias Fen" {
		t.Fatalf("auto-roster: %+v", roster)
	}
}

func TestPOVFirstPersonMeasured(t *testing.T) {
	text := "I crossed the yard before the bells rang. My boots sank in the mud. Nobody saw me leave. I kept to the fence line after that. The cold stayed with me till noon."
	facts := factsOfType(extract(t, text), "pov.first-person")
	if len(facts) != 1 || facts[0].Object != "5" {
		t.Fatalf("first-person measurement: %+v", facts)
	}
}

func TestPOVNeedsDensityNotPresence(t *testing.T) {
	// Five first-person sentences buried in a long third-person chapter: an
	// inner monologue or quoted letter must not make the book first-person.
	fp := "I crossed the yard. My boots sank. Nobody saw me. I kept walking. The cold stayed with me. "
	filler := strings.Repeat("Mara watched the road. Quill counted the lamps. Keller said nothing at all. The bells rang over the square. Rain moved in from the hills. ", 10)
	if facts := factsOfType(extract(t, fp+filler), "pov.first-person"); len(facts) != 0 {
		t.Fatalf("sparse first person measured as POV: %+v", facts)
	}
}

func TestPOVIgnoresQuotedFirstPerson(t *testing.T) {
	text := "“I saw it, and I know what I saw,” Mara said. Mara left the yard."
	if facts := factsOfType(extract(t, text), "pov.first-person"); len(facts) != 0 {
		t.Fatalf("dialogue first person counted as narration: %+v", facts)
	}
}

func TestNarratorSelfIntroduction(t *testing.T) {
	text := "Call me Wren. I kept to the fence line all morning. My feet ached before noon. The ferry left without me. I watched it go."
	facts := extract(t, text)
	evidence := factsOfType(facts, "narrator.evidence")
	if len(evidence) != 1 || evidence[0].Object != "Wren" || evidence[0].Qualifier != "self-introduction" {
		t.Fatalf("self-introduction evidence: %+v", evidence)
	}
	if name, ok := SuggestNarrator(facts); !ok || name != "Wren" {
		t.Fatalf("suggested narrator: %q %v", name, ok)
	}
}

func TestNarratorVocativeEvidence(t *testing.T) {
	text := "“You're doing that thing again, Quill,” Mara said, watching me squirm. I said nothing. My eyes stayed on the floor. The silence worked on me. I let it."
	facts := extract(t, text)
	evidence := factsOfType(facts, "narrator.evidence")
	if len(evidence) != 1 || evidence[0].Object != "Quill" || evidence[0].Qualifier != "vocative" {
		t.Fatalf("vocative evidence: %+v", evidence)
	}
}

func TestSuggestNarratorRefusesConflict(t *testing.T) {
	text := "Call me Wren. My name is Sable. I walked all morning. My feet ached before noon. Nobody waited for me."
	if name, ok := SuggestNarrator(extract(t, text)); ok {
		t.Fatalf("conflicting evidence still suggested %q", name)
	}
}

func TestNarratorPresencePerScene(t *testing.T) {
	text := "I waited by the kiln until my hands went numb. The night felt long to me.\n\n* * *\n\nI walked home alone."
	facts := ExtractChapter(ChapterInput{Text: text, Narrator: "Wren"}, testRoster())
	presence := 0
	for _, fact := range factsOfType(facts, "presence.mention") {
		if fact.Qualifier == "first-person" && firstSubject(fact) == "Wren" {
			presence++
		}
	}
	if presence != 2 {
		t.Fatalf("want narrator presence in both scenes, got %d: %+v", presence, facts)
	}
}

func TestPlaceContext(t *testing.T) {
	cases := []struct {
		text string
		name string
		want bool
	}{
		{"They met at Rossiter's after dark.", "Rossiter's", true},
		{"Rossiter's stood at the end of a narrow granite lane.", "Rossiter's", true},
		{"Kira glared at Wade.", "Wade", false},
		{"Wade pointed at Kira.", "Kira", false},
		{"The name Rossiter's sat heavily in his memory.", "Rossiter's", false},
		{"He found the note in Wendell's coat.", "Wendell's", false},
		{"They walked back to Rossiter's after the show.", "Rossiter's", true},
		{"Rossiter's sat dark beside it at that hour.", "Rossiter's", true},
		{"Kira talked to Wade.", "Wade", false},
		{"They ate at Wendell's back room near the kitchen.", "Wendell's", true},
		{"Dinner at Wendell's was always loud.", "Wendell's", true},
	}
	for _, c := range cases {
		start := strings.Index(c.text, c.name)
		if got := PlaceContext(c.text, start, start+len(c.name)); got != c.want {
			t.Errorf("PlaceContext(%q, %q) = %v, want %v", c.text, c.name, got, c.want)
		}
	}
}

func TestNameFormIgnoresGivenNameTitles(t *testing.T) {
	roster := []dialogue.RosterEntry{{Key: "lance corman", Name: "Lance Corman"}}
	facts := ExtractChapter(ChapterInput{Text: "Lance Corman crossed the yard. Lance Corman waved."}, roster)
	forms := factsOfType(facts, "name.form")
	if len(forms) != 1 || forms[0].Qualifier != "full" {
		t.Fatalf("a given name doubling as a rank must stay a full name, got %#v", forms)
	}
}

func TestFirstPersonPastAgeIsQualifiedAsPast(t *testing.T) {
	text := "“I was 25 when I joined,” Mara said. “I’m 33 now,” Mara said."
	facts := extract(t, text)
	var present, past int
	for _, fact := range factsOfType(facts, "attr.claim") {
		switch fact.Qualifier {
		case "age":
			present++
		case "age-past":
			past++
		}
	}
	if present != 1 || past != 1 {
		t.Fatalf("expected one present and one past age claim, got present=%d past=%d", present, past)
	}
}

func TestRecalledSpeechPlacesNobody(t *testing.T) {
	text := "Mara remembered the alley. “Stay with me,” Keller had said. “Help is coming.” Keller had just shrugged. “I never doubted it.”"
	facts := extract(t, text)
	recalledLines := 0
	for _, fact := range factsOfType(facts, "speech.line") {
		if firstSubject(fact) == "Keller" {
			if fact.Object != "recalled" {
				t.Fatalf("remembered line not marked recalled: %+v", fact)
			}
			recalledLines++
		}
	}
	if recalledLines < 2 {
		t.Fatalf("expected Keller's remembered lines marked, got %d", recalledLines)
	}
	for _, fact := range factsOfType(facts, "presence.mention") {
		if firstSubject(fact) == "Keller" && fact.Qualifier == "speaker" {
			t.Fatalf("remembered speech credited presence: %+v", fact)
		}
	}
}

func TestRememberedMovementPlacesNobody(t *testing.T) {
	text := "Years before, Keller had walked into this same room. Mara had left the folder on the desk and had returned her calls twice."
	facts := extract(t, text)
	for _, fact := range facts {
		if fact.Type == "presence.enter" || fact.Type == "presence.exit" {
			t.Fatalf("remembered or transitive movement created %s: %+v", fact.Type, fact)
		}
	}
}

func TestPeriodFormRememberedTagIsRecalled(t *testing.T) {
	text := "Mara watched the road.\n\n“Walk away from it.” Keller had said that twice in one winter.\n\n“You were there,” Mara said."
	facts := extract(t, text)
	for _, fact := range factsOfType(facts, "speech.line") {
		if firstSubject(fact) == "Keller" && fact.Object != "recalled" {
			t.Fatalf("period-form remembered tag not recalled: %+v", fact)
		}
	}
	for _, fact := range factsOfType(facts, "presence.mention") {
		if firstSubject(fact) == "Keller" && fact.Qualifier == "speaker" {
			t.Fatalf("remembered speaker credited presence: %+v", fact)
		}
	}
}

func TestActionBeatAttributesEverySentenceToItsSubject(t *testing.T) {
	text := "Mara glanced at Quill. “Can the kiln wait? Until noon? The clay needs another hour.”"
	facts := extract(t, text)
	if open := factsOfType(facts, "speech.unattributed"); len(open) != 0 {
		t.Fatalf("tagged quote produced ambiguity: %+v", open)
	}
	lines := factsOfType(facts, "speech.line")
	if len(lines) != 3 {
		t.Fatalf("got %d speech sentences, want 3", len(lines))
	}
	for _, line := range lines {
		if firstSubject(line) != "Mara" {
			t.Fatalf("wrong speaker: %+v", line)
		}
	}
}

func TestAmbiguousMultiSentenceQuoteHasOneFullRange(t *testing.T) {
	quote := "“The shelf is still warm. Really? Leave it overnight.”"
	for _, prefix := range []string{"", "“The kiln is off,” Mara said.\n\n"} {
		text := prefix + quote
		open := factsOfType(extract(t, text), "speech.unattributed")
		if len(open) != 1 || text[open[0].StartOffset:open[0].EndOffset] != quote {
			t.Fatalf("want one ambiguity covering the full quote, got %+v", open)
		}
	}
}

func TestPossessiveReactionBindsExplicitAddressee(t *testing.T) {
	text := "Quill broke the news to Mara. “We lost the blue glaze. The jar fell off the cart.”\n\n" +
		"Her mouth fell open. “The whole jar?”"
	lines := factsOfType(extract(t, text), "speech.line")
	if len(lines) != 3 || firstSubject(lines[2]) != "Mara" || lines[2].Qualifier != "pretag" {
		t.Fatalf("reaction did not bind the addressee: %+v", lines)
	}
}

func TestLedgerPresenceFeedsAttribution(t *testing.T) {
	text := "Mara stepped into Quill's workshop. They had been talking about Varga all week.\n\n" +
		"“Has she called you back?” Quill asked.\n\n" +
		"“Not once.”"
	facts := extract(t, text)
	lines := factsOfType(facts, "speech.line")
	replyIdx := -1
	for i := range lines {
		if lines[i].Qualifier == "inferred" {
			replyIdx = i
		}
	}
	if replyIdx < 0 || firstSubject(lines[replyIdx]) != "Mara" {
		t.Fatalf("reply not inferred to the one present respondent: %+v", lines)
	}
	if lines[replyIdx].Rule != "two_person_response" || len(lines[replyIdx].Evidence) == 0 {
		t.Fatalf("inference did not store its derivation: %+v", lines[replyIdx])
	}
	for _, fact := range factsOfType(facts, "speech.unattributed") {
		for _, name := range fact.SubjectNames {
			if name == "Varga" {
				t.Fatalf("discussed-only character entered the speaker pool: %+v", fact)
			}
		}
	}
}
