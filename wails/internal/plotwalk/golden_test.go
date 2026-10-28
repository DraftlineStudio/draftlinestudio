package plotwalk

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"draftline/internal/dialogue"
	"draftline/internal/types"
)

var update = flag.Bool("update", false, "rewrite the golden ledgers from current output")

// Rosters the fixtures assume; every name is invented prose.
var goldenRosters = map[string][]dialogue.RosterEntry{
	"three_speakers": {
		{Key: "mara", Name: "Mara"},
		{Key: "tobin", Name: "Tobin"},
		{Key: "quill", Name: "Quill"},
	},
	"pronoun_scene": {
		{Key: "keller", Name: "Keller", Aliases: []string{"Sgt Keller"}},
		{Key: "tobin", Name: "Tobin"},
	},
}

// The golden ledgers pin extraction end to end: every fact, in order, with
// subjects, objects, qualifiers, confidence, and producer. A deliberate rule
// change reruns with -update and reviews the diff; an accidental one fails.
func TestGoldenLedgers(t *testing.T) {
	fixtures, err := filepath.Glob(filepath.Join("testdata", "*.txt"))
	if err != nil || len(fixtures) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	for _, fixture := range fixtures {
		name := strings.TrimSuffix(filepath.Base(fixture), ".txt")
		t.Run(name, func(t *testing.T) {
			text, err := os.ReadFile(fixture)
			if err != nil {
				t.Fatal(err)
			}
			roster, ok := goldenRosters[name]
			if !ok {
				t.Fatalf("fixture %s has no roster in goldenRosters", name)
			}
			facts := ExtractChapter(ChapterInput{Text: string(text)}, roster)
			goldenPath := filepath.Join("testdata", name+".golden.json")
			if *update {
				encoded, err := json.MarshalIndent(facts, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(goldenPath, append(encoded, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			golden, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("missing golden file (run with -update to create): %v", err)
			}
			var want []types.Fact
			if err := json.Unmarshal(golden, &want); err != nil {
				t.Fatal(err)
			}
			if len(facts) != len(want) {
				t.Fatalf("got %d facts, golden has %d\n%s", len(facts), len(want), diffHint(facts, want))
			}
			for i := range facts {
				if !factsEqual(facts[i], want[i]) {
					t.Fatalf("fact %d differs:\n got  %+v\n want %+v", i, facts[i], want[i])
				}
			}
		})
	}
}

func factsEqual(a, b types.Fact) bool {
	if a.ID != b.ID || a.Type != b.Type || a.StartOffset != b.StartOffset || a.EndOffset != b.EndOffset ||
		a.Object != b.Object || a.Qualifier != b.Qualifier || a.Producer != b.Producer ||
		a.Confidence != b.Confidence || a.SentenceIndex != b.SentenceIndex || a.ParagraphIndex != b.ParagraphIndex {
		return false
	}
	if len(a.SubjectNames) != len(b.SubjectNames) {
		return false
	}
	for i := range a.SubjectNames {
		if a.SubjectNames[i] != b.SubjectNames[i] {
			return false
		}
	}
	return true
}

func diffHint(got, want []types.Fact) string {
	var b strings.Builder
	max := len(got)
	if len(want) > max {
		max = len(want)
	}
	for i := 0; i < max && b.Len() < 2000; i++ {
		g, w := "-", "-"
		if i < len(got) {
			g = got[i].Type + " " + strings.Join(got[i].SubjectNames, ",")
		}
		if i < len(want) {
			w = want[i].Type + " " + strings.Join(want[i].SubjectNames, ",")
		}
		if g != w {
			b.WriteString("  ")
			b.WriteString(g)
			b.WriteString("  |  ")
			b.WriteString(w)
			b.WriteString("\n")
		}
	}
	return b.String()
}
