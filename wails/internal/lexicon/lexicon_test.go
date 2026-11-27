package lexicon

import (
	"reflect"
	"testing"

	"draftline/internal/types"
)

// person mirrors the frontend fixture: an accepted auto-detected character
// whose automatic alias list holds one suspected misspelling.
func person() types.Character {
	return types.Character{
		ID:              "person",
		Name:            "Nelwin Brindle",
		Role:            "minor",
		IsAutoDetected:  true,
		DetectionStatus: "accepted",
		Aliases:         []string{"Nelwin Brindls", "Nell Brindle"},
		SpellingAliases: []string{"Nell Brindle"},
	}
}

func bookWithCharacters(characters ...types.Character) *types.BookData {
	return &types.BookData{StoryBible: types.StoryBible{Characters: characters}}
}

func assertWords(t *testing.T, book *types.BookData, want []string) {
	t.Helper()
	got := BookWords(book)
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("BookWords = %v, want %v", got, want)
	}
}

func TestIncludesAcceptedNamesAndSafeAliases(t *testing.T) {
	assertWords(t, bookWithCharacters(person()), []string{"Nelwin Brindle", "Nell Brindle"})
}

func TestKeepsPendingNameDropsRejected(t *testing.T) {
	pending := person()
	pending.DetectionStatus = "review"
	pending.DetectionScore = 1
	rejected := person()
	rejected.DetectionStatus = "rejected"
	assertWords(t, bookWithCharacters(pending, rejected), []string{"Nelwin Brindle"})
}

func TestTrustsWriterAliasesKeepsLegacyAutomaticOnesOut(t *testing.T) {
	manual := person()
	manual.IsAutoDetected = false
	assertWords(t, bookWithCharacters(manual), []string{"Nelwin Brindle", "Nelwin Brindls", "Nell Brindle"})

	legacy := person()
	legacy.SpellingAliases = nil
	assertWords(t, bookWithCharacters(legacy), []string{"Nelwin Brindle"})

	empty := person()
	empty.SpellingAliases = []string{}
	assertWords(t, bookWithCharacters(empty), []string{"Nelwin Brindle"})
}

func TestReplacesListWhenCharactersChange(t *testing.T) {
	assertWords(t, bookWithCharacters(), nil)

	renamed := person()
	renamed.Name = "Nelwin"
	renamed.SpellingAliases = []string{}
	assertWords(t, bookWithCharacters(renamed), []string{"Nelwin"})
}

func TestManualCharacterWithoutStatusCountsAsConfirmed(t *testing.T) {
	manual := types.Character{Name: "Mara Ionescu", Aliases: []string{"Mara"}}
	assertWords(t, bookWithCharacters(manual), []string{"Mara Ionescu", "Mara"})
}

func entityBook(entities ...types.EntityRecord) *types.BookData {
	return &types.BookData{Analysis: types.AnalysisData{
		EntityResolution: &types.EntityData{Entities: entities},
	}}
}

func TestPendingPlaceEntityContributesCanonicalOnly(t *testing.T) {
	place := types.EntityRecord{Canonical: "Carrowgate", Aliases: []string{"the Gate"}, Kind: "place"}
	assertWords(t, entityBook(place), []string{"Carrowgate"})
}

func TestAcceptedPlaceEntityContributesAliasesToo(t *testing.T) {
	place := types.EntityRecord{Canonical: "Carrowgate", Aliases: []string{"the Gate"}, Kind: "place", DetectionStatus: "accepted"}
	assertWords(t, entityBook(place), []string{"Carrowgate", "the Gate"})
}

func TestRejectedPlaceEntityContributesNothing(t *testing.T) {
	place := types.EntityRecord{Canonical: "Carrowgate", Aliases: []string{"the Gate"}, Kind: "place", DetectionStatus: "rejected"}
	assertWords(t, entityBook(place), nil)
}

func TestEntityLinkedToCharacterIsSkipped(t *testing.T) {
	linked := types.EntityRecord{Canonical: "Nelwin Brindle", DetectionStatus: "accepted", CharacterID: "person"}
	assertWords(t, entityBook(linked), nil)
}

func TestPlotwalkAliasAndLocationFacts(t *testing.T) {
	book := &types.BookData{Analysis: types.AnalysisData{Plotwalk: &types.PlotwalkData{Facts: []types.Fact{
		{Type: "entity.alias", Object: "Brindlesworth"},
		{Type: "setting.location", SubjectNames: []string{"Carrowgate", "the Sallow Mill"}},
		{Type: "entity.alias", Object: ""},
		{Type: "setting.location", SubjectNames: []string{""}},
		{Type: "attr.claim", Object: "ignored"},
	}}}}
	assertWords(t, book, []string{"Brindlesworth", "Carrowgate", "the Sallow Mill"})
}

func TestNilBookAndNilAnalysisDegradeGracefully(t *testing.T) {
	assertWords(t, nil, nil)
	assertWords(t, &types.BookData{}, nil)
	assertWords(t, &types.BookData{Analysis: types.AnalysisData{}}, nil)
}

func TestDeduplicatesCaseInsensitivelyKeepingFirstCasing(t *testing.T) {
	book := bookWithCharacters(person())
	book.Analysis = types.AnalysisData{
		EntityResolution: &types.EntityData{Entities: []types.EntityRecord{
			{Canonical: "NELWIN BRINDLE"},
			{Canonical: "Carrowgate"},
		}},
		Plotwalk: &types.PlotwalkData{Facts: []types.Fact{
			{Type: "setting.location", SubjectNames: []string{"carrowgate", "the Sallow Mill"}},
		}},
	}
	assertWords(t, book, []string{"Nelwin Brindle", "Nell Brindle", "Carrowgate", "the Sallow Mill"})
}
