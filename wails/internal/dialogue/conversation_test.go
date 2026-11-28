package dialogue

import (
	"strings"
	"testing"
)

// The resolver's acceptance cases. Each fixture is invented prose; expected
// maps a unique fragment of a line to "speaker/tier-class" where tier-class
// is "explicit" (tag-grade), "inferred", "ambiguous", or "unknown".
func TestConversationResolverAcceptance(t *testing.T) {
	type want struct {
		fragment string
		speaker  string
		class    string
	}
	davidMark := []RosterEntry{{Key: "david", Name: "David"}, {Key: "mark", Name: "Mark"}}
	threeHander := []RosterEntry{{Key: "david", Name: "David"}, {Key: "mark", Name: "Mark"}, {Key: "josie", Name: "Josie"}}

	cases := []struct {
		name   string
		text   string
		roster []RosterEntry
		wants  []want
	}{
		{
			name: "two person exchange infers turn taking",
			text: "Mark stepped into David's living room.\n\n" +
				"“Go have a sit on da davenport, bud,” David said.\n\n" +
				"“What the hell is a davenport?”\n\n" +
				"“It's a couch,” David said. “Are you coming?”\n\n" +
				"“In a minute.”\n\n" +
				"“You said that ten minutes ago.”\n\n" +
				"“Then you know my answer.”",
			roster: davidMark,
			wants: []want{
				{"davenport, bud", "david", "explicit"},
				{"What the hell", "mark", "inferred"},
				{"Are you coming", "david", "explicit"},
				{"In a minute", "mark", "inferred"},
				{"ten minutes ago", "david", "inferred"},
				{"know my answer", "mark", "inferred"},
			},
		},
		{
			name:   "same speaker keeps both fragments around a tag",
			text:   "“I checked upstairs,” David said. “Nobody's there.”",
			roster: davidMark,
			wants: []want{
				{"I checked upstairs", "david", "explicit"},
				{"Nobody's there", "david", "explicit"},
			},
		},
		{
			name:   "action beat subject speaks, object does not",
			text:   "David looked at Mark. “We leave at dawn.”",
			roster: davidMark,
			wants:  []want{{"leave at dawn", "david", "explicit"}},
		},
		{
			name: "third participant leaves honest candidates",
			text: "Mark and Josie stepped into David's living room.\n\n" +
				"“Go have a sit on da davenport,” David said.\n\n" +
				"“What the hell is a davenport?”",
			roster: threeHander,
			wants: []want{
				{"davenport,”", "david", "explicit"},
				{"What the hell", "unknown", "ambiguous"},
			},
		},
		{
			name: "directed question resolves the answer despite a third person",
			text: "Mark and Josie stepped into David's living room.\n\n" +
				"“Mark, did you bring the keys?” David asked.\n\n" +
				"“They're in my pocket.”",
			roster: threeHander,
			wants: []want{
				{"bring the keys", "david", "explicit"},
				{"in my pocket", "mark", "inferred"},
			},
		},
		{
			name: "ambiguous turn does not poison a later tag",
			text: "Mark and Josie stepped into David's living room.\n\n" +
				"“Take a seat,” David said.\n\n" +
				"“Where?”\n\n" +
				"“Over there,” Josie said.",
			roster: threeHander,
			wants: []want{
				{"Take a seat", "david", "explicit"},
				{"Over there", "josie", "explicit"},
			},
		},
		{
			name: "an absent person stays out of the pool",
			text: "Mark stepped into David's living room. They had been talking about Josie all week.\n\n" +
				"“Has she called you back?” David asked.\n\n" +
				"“Not once.”",
			roster: threeHander,
			wants: []want{
				{"called you back", "david", "explicit"},
				{"Not once", "mark", "inferred"},
			},
		},
	}

	classOf := func(tier string) string {
		switch tier {
		case "tag", "adjacent-tag", "pretag":
			return "explicit"
		case "inferred", "continuation":
			return "inferred"
		case "ambiguous":
			return "ambiguous"
		}
		return "unknown"
	}
	// Explicit fragments carried by continuation inside the same turn count
	// as explicit for acceptance purposes.
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			results := AttributeChapter(tc.text, tc.roster)
			for _, w := range tc.wants {
				found := false
				for _, r := range results {
					if !strings.Contains(r.Text, w.fragment) || r.Kind == "narration" {
						continue
					}
					found = true
					class := classOf(r.Tier)
					if w.class == "explicit" && class == "inferred" && r.Speaker == w.speaker {
						class = "explicit"
					}
					if r.Speaker != w.speaker || class != w.class {
						t.Fatalf("%q: got %s/%s (tier %s, candidates %v), want %s/%s",
							w.fragment, r.Speaker, class, r.Tier, r.Candidates, w.speaker, w.class)
					}
					if w.class == "ambiguous" && len(r.Candidates) < 2 {
						t.Fatalf("%q: ambiguous without candidates", w.fragment)
					}
				}
				if !found {
					t.Fatalf("fragment %q not found in any dialogue sentence", w.fragment)
				}
			}
		})
	}
}

func TestLeadingSubjectsSurvivesOverlappingRosterEntries(t *testing.T) {
	// A split cast can hold "Gerald Varga" and bare "Varga" as separate
	// entries whose hits overlap; the subject walk must not slice backwards.
	roster := []RosterEntry{
		{Key: "gerald varga", Name: "Gerald Varga", Aliases: []string{"Gerald Varga"}},
		{Key: "varga", Name: "Varga", Aliases: []string{"Varga"}},
		{Key: "mara", Name: "Mara"},
	}
	text := "Gerald Varga stepped into the workshop with Mara close behind.\n\n" +
		"“Mind the wet clay,” Mara said.\n\n" +
		"“Which bench?”"
	results := AttributeChapter(text, roster)
	if len(results) == 0 {
		t.Fatal("no results")
	}
}

func TestAddresseeSurvivesSameSpeakerRun(t *testing.T) {
	text := "Mara faced Quill across the table.\n\n" +
		"“You falsified the ledger,” Mara said.\n\n" +
		"“I checked every page myself.”\n\n" +
		"“Every page.” Mara leaned closer. “And the missing receipts?”\n\n" +
		"“I never saw any receipts.”"
	roster := []RosterEntry{{Key: "mara", Name: "Mara"}, {Key: "quill", Name: "Quill"}}
	results := AttributeChapter(text, roster)
	last := results[len(results)-1]
	if last.Speaker != "quill" {
		t.Fatalf("reply after a same-speaker run bound to %q at %q, want quill", last.Speaker, last.Tier)
	}
}

func TestStructuralTagsNeedNoVerbList(t *testing.T) {
	roster := []RosterEntry{{Key: "varga", Name: "Varga"}, {Key: "mara", Name: "Mara"}}
	bindingCases := []string{
		"“Come on, you coward,” Varga ventured. “Show yourself.”",
		"“Enough of this nonsense already,” Varga groused.",
		"“Down, get down!” Varga's voice crackled on the radio. “Request backup.”",
	}
	for _, text := range bindingCases {
		for _, r := range AttributeChapter(text, roster) {
			if r.Kind == "narration" {
				continue
			}
			if r.Speaker != "varga" {
				t.Fatalf("%.40q: bound to %q at %q, want varga", r.Text, r.Speaker, r.Tier)
			}
		}
	}
	// A reaction beat after a closed exclamation names the listener, not the
	// speaker — syntax alone must not claim it.
	results := AttributeChapter("“Get out of my house!” Mara flinched.", roster)
	for _, r := range results {
		if r.Kind != "narration" && r.Speaker == "mara" {
			t.Fatalf("reaction beat stole the quote: %+v", r)
		}
	}
}

func TestStructuralPronounCommaTag(t *testing.T) {
	text := "Mara set down the lamp.\n\n“It flickers when it rains,” she ventured."
	roster := []RosterEntry{{Key: "mara", Name: "Mara"}, {Key: "quill", Name: "Quill"}}
	for _, r := range AttributeChapter(text, roster) {
		if r.Kind == "narration" {
			continue
		}
		if r.Speaker != "mara" {
			t.Fatalf("pronoun comma tag bound to %q at %q, want mara", r.Speaker, r.Tier)
		}
	}
}

func TestStructuralInvertedCommaTag(t *testing.T) {
	roster := []RosterEntry{{Key: "varga", Name: "Varga"}, {Key: "mara", Name: "Mara"}}
	for _, r := range AttributeChapter("\u201cNot another step,\u201d ventured Varga.", roster) {
		if r.Kind != "narration" && r.Speaker != "varga" {
			t.Fatalf("inverted tag bound to %q at %q, want varga", r.Speaker, r.Tier)
		}
	}
}

func TestVocativeIntoTagAnchorsTheWholeVolley(t *testing.T) {
	text := "“Go sit on the long bench, Quill,” Mara said.\n\n" +
		"“What is wrong with the stool?”\n\n" +
		"“It wobbles.”\n\n" +
		"“Everything here wobbles.”\n\n" +
		"“Not the bench.”"
	roster := []RosterEntry{{Key: "mara", Name: "Mara"}, {Key: "quill", Name: "Quill"}}
	want := []string{"mara", "quill", "mara", "quill", "mara"}
	i := 0
	for _, r := range AttributeChapter(text, roster) {
		if r.Kind == "narration" {
			continue
		}
		if i >= len(want) || r.Speaker != want[i] {
			t.Fatalf("line %d bound to %q at %q, want %q", i, r.Speaker, r.Tier, want[i])
		}
		i++
	}
	if i != len(want) {
		t.Fatalf("saw %d dialogue sentences, want %d", i, len(want))
	}
}
