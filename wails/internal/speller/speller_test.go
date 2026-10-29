package speller

import (
	"reflect"
	"sync"
	"testing"
)

var (
	dictCache   = map[string]*Dictionary{}
	dictCacheMu sync.Mutex
)

func loadFor(t *testing.T, language string) *Dictionary {
	t.Helper()
	dictCacheMu.Lock()
	defer dictCacheMu.Unlock()
	if dict := dictCache[language]; dict != nil {
		return dict
	}
	dict, err := Load(language)
	if err != nil {
		t.Fatalf("Load(%s): %v", language, err)
	}
	dictCache[language] = dict
	return dict
}

func emptyConfig() *WordConfig {
	return &WordConfig{
		Custom:  map[string]struct{}{},
		Ignored: map[string]struct{}{},
		Bundled: map[string]struct{}{},
	}
}

func TestWordNormalization(t *testing.T) {
	t.Run("canonicalizes typographic apostrophes before dictionary lookup", func(t *testing.T) {
		for typed, want := range map[string]string{
			"couldn’t": "couldn't",
			"wouldn‘t": "wouldn't",
			"didnʼt":   "didn't",
			"isn＇t":    "isn't",
		} {
			if got := NormalizeWord(typed); got != want {
				t.Errorf("NormalizeWord(%q) = %q, want %q", typed, got, want)
			}
		}
	})

	t.Run("keeps dictionary roots independent of apostrophe typography", func(t *testing.T) {
		if got := DictionaryRoot("FleetCom’s"); got != "FleetCom" {
			t.Errorf("curly root = %q", got)
		}
		if got := DictionaryRoot("FleetCom's"); got != "FleetCom" {
			t.Errorf("straight root = %q", got)
		}
		if got := NormalizeWordList([]string{"FleetCom’s", "FleetCom's"}, false); !reflect.DeepEqual(got, []string{"FleetCom"}) {
			t.Errorf("normalized list = %v", got)
		}
	})

	t.Run("treats accented Latin words as whole words, not split at the diacritic", func(t *testing.T) {
		if got := DictionaryRoot("café’s"); got != "café" {
			t.Errorf("café root = %q", got)
		}
		if got := DictionaryRoot(`"naïve,"`); got != "naïve" {
			t.Errorf("naïve root = %q", got)
		}
		if got := NormalizeWordList([]string{"Señora Peña"}, true); !reflect.DeepEqual(got, []string{"Peña", "Señora"}) {
			t.Errorf("tokenized names = %v", got)
		}
	})

	t.Run("expands confirmed multi-word names and aliases into transient words", func(t *testing.T) {
		got := NormalizeWordList([]string{"Mara Ionescu", "Detective Hanlon’s", "O’Brien"}, true)
		want := map[string]bool{"Mara": true, "Ionescu": true, "Detective": true, "Hanlon": true, "O'Brien": true}
		if len(got) != len(want) {
			t.Fatalf("tokens = %v", got)
		}
		for _, token := range got {
			if !want[token] {
				t.Errorf("unexpected token %q in %v", token, got)
			}
		}
	})
}

func TestCheckWordSemantics(t *testing.T) {
	dict := loadFor(t, "en_US")

	t.Run("checks smart-apostrophe contractions and project names against canonical forms", func(t *testing.T) {
		cfg := configWithIgnoredLower("mara", "ionescu")
		cfg.Bundled["glock"] = struct{}{}
		for _, word := range []string{"couldn’t", "wouldn‘t", "Mara", "Ionescu’s", "Glock", "glock’s"} {
			if !dict.CheckWord(word, cfg) {
				t.Errorf("CheckWord(%q) = false, want true", word)
			}
		}
		for _, suggestion := range dict.ImmediateSuggestions("couldn’t", cfg, 5) {
			if suggestion == "couldn't" {
				t.Errorf("a correct word should not suggest itself: %v", suggestion)
			}
		}
	})

	t.Run("keeps dictionary checks case-sensitive", func(t *testing.T) {
		cfg := emptyConfig()
		if !dict.CheckWord("Tuesday", cfg) {
			t.Error("Tuesday should pass")
		}
		if dict.CheckWord("tuesday", cfg) {
			t.Error("tuesday should fail")
		}
		if !dict.CheckWord("Tuesday", cfg) {
			t.Error("Tuesday should still pass")
		}
		if dict.CheckWord("tuesday", cfg) {
			t.Error("tuesday should still fail")
		}
	})

	t.Run("accepts ordinals", func(t *testing.T) {
		for _, word := range []string{"1st", "2nd", "3rd", "11th", "42nd"} {
			if !dict.CheckWord(word, emptyConfig()) {
				t.Errorf("CheckWord(%q) = false, want true", word)
			}
		}
	})

	t.Run("flags a confirmed name wearing a bare s and offers the possessive first", func(t *testing.T) {
		cfg := configWithIgnoredLower("mara", "ionescu")
		if !dict.CheckWord("Ionescu", cfg) {
			t.Error("Ionescu should pass")
		}
		if !dict.CheckWord("Ionescu’s", cfg) {
			t.Error("Ionescu’s should pass")
		}
		if dict.CheckWord("Ionescus", cfg) {
			t.Error("Ionescus should be flagged")
		}
		if got := dict.ImmediateSuggestions("Ionescus", cfg, 5); len(got) == 0 || got[0] != "Ionescu's" {
			t.Errorf("immediate suggestions = %v, want Ionescu's first", got)
		}
		suggestions := dict.Suggest("Ionescus", cfg, 5)
		found := false
		for _, suggestion := range suggestions {
			if suggestion == "Ionescu's" {
				found = true
			}
		}
		if !found {
			t.Errorf("Suggest = %v, want Ionescu's included", suggestions)
		}
	})

	t.Run("keeps a real word that happens to shadow a name plus s", func(t *testing.T) {
		cfg := configWithIgnoredLower("rose")
		if !dict.CheckWord("roses", cfg) {
			t.Error("roses should pass")
		}
		if !dict.CheckWord("Roses", cfg) {
			t.Error("Roses should pass")
		}
	})

	t.Run("offers the accepted casing as the first suggestion for a miscapitalized word", func(t *testing.T) {
		if got := dict.CaseCorrection("tuesday"); got != "Tuesday" {
			t.Errorf("CaseCorrection(tuesday) = %q", got)
		}
		if got := dict.CaseCorrection("Tuesday"); got != "" {
			t.Errorf("CaseCorrection(Tuesday) = %q, want empty", got)
		}
		if got := dict.ImmediateSuggestions("tuesday", emptyConfig(), 5); len(got) == 0 || got[0] != "Tuesday" {
			t.Errorf("immediate = %v, want Tuesday first", got)
		}
		suggestions := dict.Suggest("tuesday", emptyConfig(), 5)
		found := false
		for _, suggestion := range suggestions {
			if suggestion == "Tuesday" {
				found = true
			}
		}
		if !found {
			t.Errorf("Suggest(tuesday) = %v, want Tuesday included", suggestions)
		}
	})
}

func configWithIgnoredLower(keys ...string) *WordConfig {
	cfg := emptyConfig()
	for _, key := range keys {
		cfg.Ignored[key] = struct{}{}
	}
	return cfg
}

func TestBundledVocabulary(t *testing.T) {
	cases := []struct {
		language string
		accepts  []string
		rejects  []string
	}{
		{
			language: "en_US",
			accepts: []string{
				"responder", "responders", "lockdown", "takedown", "bystanders",
				"grey", "whisky", "cancelled", "towards",
				"café", "naïve", "fiancée",
				"Tuesday", "January", "Paris",
			},
			rejects: []string{"recieve", "teh", "definately", "xyzzt", "tuesday", "january", "paris"},
		},
		{
			language: "en_GB",
			accepts: []string{
				"colour", "honour", "travelling", "fibre", "centre", "grey", "whisky",
				"realise", "organise", "apologise",
				"realize", "organize", "apologize",
			},
			rejects: []string{"color", "honor", "center", "traveling", "fiber", "recieve", "definately"},
		},
		{
			language: "en_CA",
			accepts:  []string{"colour", "honour", "centre", "travelled", "grey", "whisky", "realize", "organize"},
			rejects:  []string{"realise", "organise", "traveling", "recieve", "definately"},
		},
		{
			language: "en_AU",
			accepts:  []string{"colour", "honour", "centre", "travelled", "grey", "whisky", "realise", "organise"},
			rejects:  []string{"realize", "organize", "center", "traveling", "recieve", "definately"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.language, func(t *testing.T) {
			dict := loadFor(t, tc.language)
			for _, word := range tc.accepts {
				if !dict.Check(word) {
					t.Errorf("%s: Check(%q) = false, want true", tc.language, word)
				}
			}
			for _, word := range tc.rejects {
				if dict.Check(word) {
					t.Errorf("%s: Check(%q) = true, want false", tc.language, word)
				}
			}
		})
	}
}

func TestSupplement(t *testing.T) {
	supplement := LoadSupplement()
	t.Run("carries the contemporary vocabulary SCOWL lacks", func(t *testing.T) {
		for _, word := range []string{"glock", "lockpick", "lockpicks", "deco", "flashbang", "passcode", "wi", "fi", "eotech", "holosun", "sightmark", "primaryarms"} {
			if _, ok := supplement[word]; !ok {
				t.Errorf("supplement missing %q", word)
			}
		}
	})

	t.Run("lists only words the base dictionary rejects, so upgrades prune it honestly", func(t *testing.T) {
		dict := loadFor(t, "en_US")
		for word := range supplement {
			if dict.Check(word) {
				t.Errorf("supplement word %q is already in the dictionary", word)
			}
		}
	})
}

func TestSuggestionIndex(t *testing.T) {
	dict := loadFor(t, "en_US")

	t.Run("suggests close words for real misspellings", func(t *testing.T) {
		for misspelled, want := range map[string]string{
			"recieve":    "receive",
			"definately": "definitely",
			"tommorrow":  "tomorrow",
		} {
			suggestions := dict.Suggest(misspelled, emptyConfig(), 5)
			found := false
			for _, suggestion := range suggestions {
				if suggestion == want {
					found = true
				}
			}
			if !found {
				t.Errorf("Suggest(%q) = %v, want %q included", misspelled, suggestions, want)
			}
		}
	})

	t.Run("matches the typed casing and apostrophes", func(t *testing.T) {
		suggestions := dict.Suggest("Recieve", emptyConfig(), 5)
		if len(suggestions) == 0 || suggestions[0] != "Receive" {
			t.Errorf("Suggest(Recieve) = %v, want Receive first", suggestions)
		}
	})
}

func TestNearWords(t *testing.T) {
	codex := []string{"Glorpashlorp", "Nelwin", "Brindlemere"}

	got := NearWords("Gorpshlorp", codex, 5)
	if len(got) != 1 || got[0] != "Glorpashlorp" {
		t.Errorf("NearWords(Gorpshlorp) = %v, want [Glorpashlorp]", got)
	}

	// The canonical casing is the suggestion, whatever the typo's casing.
	got = NearWords("nelwyn", codex, 5)
	if len(got) != 1 || got[0] != "Nelwin" {
		t.Errorf("NearWords(nelwyn) = %v, want [Nelwin]", got)
	}

	// The correctly spelled name is not its own suggestion.
	if got = NearWords("Glorpashlorp", codex, 5); len(got) != 0 {
		t.Errorf("NearWords(exact match) = %v, want none", got)
	}

	// Short words keep the tighter distance bound of the indexed search.
	if got = NearWords("Nlwn", codex, 5); len(got) != 0 {
		t.Errorf("NearWords(Nlwn) = %v, want none at distance 2 from a short word", got)
	}

	// Far-off words stay out entirely.
	if got = NearWords("Harbor", codex, 5); len(got) != 0 {
		t.Errorf("NearWords(Harbor) = %v, want none", got)
	}
}

func BenchmarkLoadDictionary(b *testing.B) {
	for b.Loop() {
		if _, err := Load("en_US"); err != nil {
			b.Fatal(err)
		}
	}
}
