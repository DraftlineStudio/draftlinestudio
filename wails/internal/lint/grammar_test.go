package lint

import (
	"reflect"
	"testing"

	"draftline/internal/types"
)

func byRule(text, rule string) []issue {
	var kept []issue
	for _, is := range analyzeGrammar(text) {
		if is.rule == rule {
			kept = append(kept, is)
		}
	}
	return kept
}

func flaggedSpans(text, rule string) []string {
	spans := []string{}
	for _, is := range byRule(text, rule) {
		spans = append(spans, text[is.from:is.to])
	}
	return spans
}

func replacementsOf(issues []issue) [][]string {
	out := [][]string{}
	for _, is := range issues {
		out = append(out, is.replacements)
	}
	return out
}

func expectSpans(t *testing.T, text, rule string, want []string) {
	t.Helper()
	if got := flaggedSpans(text, rule); !reflect.DeepEqual(got, want) {
		t.Errorf("%q %s spans = %v, want %v", text, rule, got, want)
	}
}

func expectNone(t *testing.T, text, rule string) {
	t.Helper()
	if got := byRule(text, rule); len(got) != 0 {
		t.Errorf("%q %s = %+v, want none", text, rule, got)
	}
}

func TestSentenceCapitalization(t *testing.T) {
	t.Run("flags a lower-case word opening a paragraph", func(t *testing.T) {
		issues := byRule("the ferry left without her.", "sentence-capitalization")
		if len(issues) != 1 {
			t.Fatalf("issues = %+v, want 1", issues)
		}
		if issues[0].from != 0 || issues[0].to != 3 {
			t.Errorf("span = [%d,%d], want [0,3]", issues[0].from, issues[0].to)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{"The"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
	})

	t.Run("flags a lower-case word after a sentence-ending mark", func(t *testing.T) {
		expectSpans(t, "The ferry left. she watched it go.", "sentence-capitalization", []string{"she"})
		expectSpans(t, "Was it too late? probably.", "sentence-capitalization", []string{"probably"})
		expectSpans(t, "Stop! come back here.", "sentence-capitalization", []string{"come"})
	})

	t.Run("offers the capitalized word as the fix", func(t *testing.T) {
		issues := byRule("The ferry left. she watched it go.", "sentence-capitalization")
		if !reflect.DeepEqual(issues[0].replacements, []string{"She"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
	})

	t.Run("leaves dialogue tags alone", func(t *testing.T) {
		expectNone(t, "“Come back!” she shouted across the pier.", "sentence-capitalization")
		expectNone(t, "“Where now?” he asked.", "sentence-capitalization")
	})

	t.Run("leaves a pause after an ellipsis alone", func(t *testing.T) {
		expectNone(t, "She waited... nothing happened.", "sentence-capitalization")
	})

	t.Run("leaves abbreviations and initials alone", func(t *testing.T) {
		expectNone(t, "They packed pens, ink, etc. and left at dawn.", "sentence-capitalization")
		expectNone(t, "The train leaves at 6 p.m. tonight.", "sentence-capitalization")
		expectNone(t, "The office sat at 4 Hemlock Ave. beside the bakery.", "sentence-capitalization")
	})

	t.Run("leaves camel-case brands and alphanumeric words alone", func(t *testing.T) {
		expectNone(t, "She sold the lamp online. eBay took a cut.", "sentence-capitalization")
		expectNone(t, "The player died. mp3s were obsolete anyway.", "sentence-capitalization")
	})

	t.Run("leaves the pronoun to the pronoun rule, contractions included", func(t *testing.T) {
		expectNone(t, "The door opened. i stepped inside.", "sentence-capitalization")
		expectSpans(t, "i’m not ready.", "pronoun-i", []string{"i"})
		expectNone(t, "i’m not ready.", "sentence-capitalization")
	})
}

func TestArticleAgreement(t *testing.T) {
	t.Run("flags the wrong article before a vowel or consonant sound", func(t *testing.T) {
		if got := byRule("She kept a umbrella by the door.", "article-agreement"); len(got) != 1 {
			t.Errorf("a umbrella = %+v, want 1", got)
		}
		if got := byRule("He was an builder of small boats.", "article-agreement"); len(got) != 1 {
			t.Errorf("an builder = %+v, want 1", got)
		}
	})

	t.Run("treats a silent h as a vowel sound in both spelling conventions", func(t *testing.T) {
		expectNone(t, "It was an honor to serve.", "article-agreement")
		expectNone(t, "It was an honour to serve.", "article-agreement")
		expectNone(t, "They waited an hour in an honest queue.", "article-agreement")
	})
}

func TestMissingApostrophes(t *testing.T) {
	t.Run("flags apostrophe-less contractions, the dictionary words im and ive included", func(t *testing.T) {
		expectSpans(t, "If you fall im going too.", "missing-apostrophe", []string{"im"})
		expectSpans(t, "Honestly ive had worse mornings.", "missing-apostrophe", []string{"ive"})
		expectSpans(t, "He dont care and youre next.", "missing-apostrophe", []string{"dont", "youre"})
	})

	t.Run("preserves the typed capitalization in the fix", func(t *testing.T) {
		if got := byRule("Dont wait up.", "missing-apostrophe")[0].replacements; !reflect.DeepEqual(got, []string{"Don’t"}) {
			t.Errorf("Dont fix = %v", got)
		}
		if got := byRule("im not ready.", "missing-apostrophe")[0].replacements; !reflect.DeepEqual(got, []string{"I’m"}) {
			t.Errorf("im fix = %v", got)
		}
	})

	t.Run("leaves acronyms, shouting, and containing words alone", func(t *testing.T) {
		expectNone(t, "She sent an IM from the lobby.", "missing-apostrophe")
		expectNone(t, "The sign read DONT WALK.", "missing-apostrophe")
		expectNone(t, "A slim grim rim.", "missing-apostrophe")
	})
}

func TestItsVersusIts(t *testing.T) {
	t.Run("flags its before a determiner or verb form as grammar", func(t *testing.T) {
		issues := byRule("I think its been a long day.", "its-contraction")
		if len(issues) != 1 || issues[0].kind != "grammar" {
			t.Fatalf("its been = %+v, want one grammar issue", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{"it’s"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
		expectSpans(t, "Its not the heat.", "its-contraction", []string{"Its"})
		if got := byRule("Its not the heat.", "its-contraction")[0].replacements; !reflect.DeepEqual(got, []string{"It’s"}) {
			t.Errorf("Its fix = %v", got)
		}
	})

	t.Run("flags its before a gerund as a softer style question", func(t *testing.T) {
		issues := byRule("Maybe its raining there too.", "its-contraction")
		if len(issues) != 1 || issues[0].kind != "style" {
			t.Fatalf("its raining = %+v, want one style issue", issues)
		}
	})

	t.Run("leaves the possessive alone", func(t *testing.T) {
		expectNone(t, "The dog wagged its tail.", "its-contraction")
		expectNone(t, "We admired its opening scene and feared its sting.", "its-contraction")
		expectNone(t, "The charity kept its not-for-profit status.", "its-contraction")
	})
}

func TestWereVersusWere(t *testing.T) {
	t.Run("flags sentence-opening Were before not or gonna", func(t *testing.T) {
		expectSpans(t, "Were not lost. Were gonna be fine.", "were-contraction", []string{"Were", "Were"})
		if got := byRule("Were not lost.", "were-contraction")[0].replacements; !reflect.DeepEqual(got, []string{"We’re"}) {
			t.Errorf("Were fix = %v", got)
		}
		expectSpans(t, "“Were not done here,” she warned.", "were-contraction", []string{"Were"})
	})

	t.Run("leaves questions, inversions, and the plain past tense alone", func(t *testing.T) {
		expectNone(t, "Were you there when it happened?", "were-contraction")
		expectNone(t, "Were all the doors locked?", "were-contraction")
		expectNone(t, "They were not ready for the storm.", "were-contraction")
	})
}

func TestDialogueTagPunctuation(t *testing.T) {
	t.Run("turns the period before a tag into a comma", func(t *testing.T) {
		issues := byRule("“Leave the lantern.” Marcus said.", "dialogue-tag-punctuation")
		if len(issues) != 1 {
			t.Fatalf("issues = %+v, want 1", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{",” Marcus said"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
	})

	t.Run("lowercases a bare pronoun in the tag", func(t *testing.T) {
		if got := byRule("“Leave it.” He said.", "dialogue-tag-punctuation")[0].replacements; !reflect.DeepEqual(got, []string{",” he said"}) {
			t.Errorf("period tag = %v", got)
		}
		if got := byRule("“Leave it!” He shouted.", "dialogue-tag-punctuation")[0].replacements; !reflect.DeepEqual(got, []string{"!” he shouted"}) {
			t.Errorf("shout tag = %v", got)
		}
	})

	t.Run("leaves a new sentence after the quote alone", func(t *testing.T) {
		expectNone(t, "“Go home.” Marcus said nothing more that night.", "dialogue-tag-punctuation")
		expectNone(t, "“Go home.” He asked the ferryman for passage.", "dialogue-tag-punctuation")
	})

	t.Run("leaves a correctly punctuated tag alone", func(t *testing.T) {
		expectNone(t, "“Leave the lantern,” Marcus said.", "dialogue-tag-punctuation")
		expectNone(t, "“Where now?” he asked.", "dialogue-tag-punctuation")
	})
}

func TestCommaCapitalization(t *testing.T) {
	t.Run("flags an adverb that is never a proper noun", func(t *testing.T) {
		issues := byRule("Relax, Just breathe through it.", "comma-capitalization")
		if len(issues) != 1 {
			t.Fatalf("issues = %+v, want 1", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{"just"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
	})

	t.Run("leaves names and ordinary commas alone", func(t *testing.T) {
		expectNone(t, "Later, Marcus found the trail.", "comma-capitalization")
		expectNone(t, "Relax, just breathe through it.", "comma-capitalization")
	})
}

func fixesOf(text, rule string) []string {
	fixes := []string{}
	for _, is := range byRule(text, rule) {
		fixes = append(fixes, is.replacements[0])
	}
	return fixes
}

func TestStraightQuotes(t *testing.T) {
	t.Run("curls double quotes by direction", func(t *testing.T) {
		if got := fixesOf(`"Morning," she said. "Already?"`, "straight-quote"); !reflect.DeepEqual(got, []string{"“", "”", "“", "”"}) {
			t.Errorf("fixes = %v", got)
		}
	})

	t.Run("treats a quote after an opening bracket or dash as opening", func(t *testing.T) {
		if got := fixesOf(`He wrote ("loosely") in the margin.`, "straight-quote"); !reflect.DeepEqual(got, []string{"“", "”"}) {
			t.Errorf("fixes = %v", got)
		}
	})

	t.Run("curls apostrophes inside and after words", func(t *testing.T) {
		if got := fixesOf("It wasn't the dogs' fault.", "straight-quote"); !reflect.DeepEqual(got, []string{"’", "’"}) {
			t.Errorf("fixes = %v", got)
		}
	})

	t.Run("knows elisions and decades from opening single quotes", func(t *testing.T) {
		if got := fixesOf("Back in '92 they called 'em heroes.", "straight-quote"); !reflect.DeepEqual(got, []string{"’", "’"}) {
			t.Errorf("fixes = %v", got)
		}
		if got := fixesOf("She hummed 'some old tune' twice.", "straight-quote"); !reflect.DeepEqual(got, []string{"‘", "’"}) {
			t.Errorf("fixes = %v", got)
		}
	})

	t.Run("leaves curly quotes alone", func(t *testing.T) {
		expectNone(t, "“Morning,” she said. It wasn’t late.", "straight-quote")
	})
}

func TestSpacing(t *testing.T) {
	t.Run("flags doubled spaces between words", func(t *testing.T) {
		issues := byRule("The door  closed.", "double-space")
		if len(issues) != 1 {
			t.Fatalf("issues = %+v, want 1", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{" "}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
	})

	t.Run("flags a space before punctuation and offers removal", func(t *testing.T) {
		issues := byRule("Wait , what ?", "space-before-punctuation")
		if len(issues) != 2 {
			t.Fatalf("issues = %+v, want 2", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{""}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
	})

	t.Run("leaves spaced ellipses and single spaces alone", func(t *testing.T) {
		expectNone(t, "She waited . . . then knocked.", "space-before-punctuation")
		expectNone(t, "The door closed.", "double-space")
	})
}

func TestDoubleHyphens(t *testing.T) {
	t.Run("offers an em dash for a typed double hyphen", func(t *testing.T) {
		issues := byRule("He paused--then ran.", "double-hyphen")
		if len(issues) != 1 {
			t.Fatalf("issues = %+v, want 1", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{"—"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
	})

	t.Run("leaves longer rules and single hyphens alone", func(t *testing.T) {
		expectNone(t, "A well-known divider: ----", "double-hyphen")
	})
}

func TestAnalyzeTypography(t *testing.T) {
	t.Run("returns only typography fixes, in order", func(t *testing.T) {
		issues := analyzeTypography(`He paused--then "stopped" and waited...`)
		rules := []string{}
		for _, is := range issues {
			rules = append(rules, is.rule)
		}
		want := []string{"double-hyphen", "straight-quote", "straight-quote", "ellipsis"}
		if !reflect.DeepEqual(rules, want) {
			t.Errorf("rules = %v, want %v", rules, want)
		}
	})

	t.Run("works while the live grammar check is off", func(t *testing.T) {
		engine := NewEngine()
		engine.Configure(types.AppSettings{GrammarCheckEnabled: false, StyleCheckEnabled: true})
		resp := engine.LintBlocks(types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: `its been "quiet" here`}}})
		kinds := []string{}
		for _, is := range resp.Results[0].Issues {
			kinds = append(kinds, is.Kind)
		}
		if !reflect.DeepEqual(kinds, []string{"style", "style"}) {
			t.Errorf("kinds = %v", kinds)
		}
		typo := engine.LintBlocks(types.LintRequest{Mode: "typography", Blocks: []types.LintBlock{{ID: "b", Text: `"quiet"`}}})
		if len(typo.Results[0].Issues) != 2 {
			t.Errorf("typography issues = %+v, want 2", typo.Results[0].Issues)
		}
	})
}

func TestStyleToggle(t *testing.T) {
	text := `its been "quiet" here`

	t.Run("silences style findings while grammar findings survive, and back", func(t *testing.T) {
		engine := NewEngine()
		engine.Configure(types.AppSettings{GrammarCheckEnabled: true, StyleCheckEnabled: false})
		kinds := map[string]bool{}
		for _, is := range engine.LintBlocks(types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: text}}}).Results[0].Issues {
			kinds[is.Kind] = true
		}
		if !kinds["grammar"] || kinds["style"] {
			t.Errorf("kinds = %v, want grammar only", kinds)
		}
		engine.Configure(types.AppSettings{GrammarCheckEnabled: true, StyleCheckEnabled: true})
		kinds = map[string]bool{}
		for _, is := range engine.LintBlocks(types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: text}}}).Results[0].Issues {
			kinds[is.Kind] = true
		}
		if !kinds["style"] {
			t.Errorf("kinds = %v, want style present", kinds)
		}
	})

	t.Run("returns nothing when both checks are off", func(t *testing.T) {
		engine := NewEngine()
		engine.Configure(types.AppSettings{GrammarCheckEnabled: false, StyleCheckEnabled: false})
		issues := engine.LintBlocks(types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: text}}}).Results[0].Issues
		if len(issues) != 0 {
			t.Errorf("issues = %+v, want none", issues)
		}
	})
}

func TestEndMarkConflictsAndEllipses(t *testing.T) {
	t.Run("flags a period trailing a stronger mark", func(t *testing.T) {
		issues := byRule("You are going to regret this!.", "conflicting-end-marks")
		if len(issues) != 1 {
			t.Fatalf("issues = %+v, want 1", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{"!"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
		expectSpans(t, "Really?.", "conflicting-end-marks", []string{"?."})
	})

	t.Run("leaves an ellipsis after a mark alone", func(t *testing.T) {
		expectNone(t, "No!... not like this.", "conflicting-end-marks")
	})

	t.Run("offers the ellipsis character for typed periods, as style", func(t *testing.T) {
		issues := byRule("She waited... nothing happened.", "ellipsis")
		if len(issues) != 1 || issues[0].kind != "style" {
			t.Fatalf("issues = %+v, want one style issue", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{"…"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
		expectNone(t, "She waited… nothing happened.", "ellipsis")
	})
}

func TestPronounCapitalization(t *testing.T) {
	t.Run("flags a standalone lower-case i and offers I", func(t *testing.T) {
		issues := byRule("She said i could stay until morning.", "pronoun-i")
		if len(issues) != 1 {
			t.Fatalf("issues = %+v, want 1", issues)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{"I"}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
		expectSpans(t, "She said i could stay until morning.", "pronoun-i", []string{"i"})
	})

	t.Run("flags the i that opens a contraction", func(t *testing.T) {
		expectSpans(t, "Tomorrow i’ll pack, and i’ve said so.", "pronoun-i", []string{"i", "i"})
		expectSpans(t, "Honestly i'm done, i'd say.", "pronoun-i", []string{"i", "i"})
	})

	t.Run("flags i at the end of a sentence or before punctuation", func(t *testing.T) {
		expectSpans(t, "It was i.", "pronoun-i", []string{"i"})
		expectSpans(t, "Can i come along, or should i wait?", "pronoun-i", []string{"i", "i"})
	})

	t.Run("leaves i inside words, references, and hyphenations alone", func(t *testing.T) {
		expectNone(t, "The argument held, i.e. nobody moved.", "pronoun-i")
		expectNone(t, "The i-beam carried the whole floor.", "pronoun-i")
		expectNone(t, "A pi symbol marked the page.", "pronoun-i")
	})
}

func TestRepeatedWords(t *testing.T) {
	t.Run("flags the second word of a doubled pair", func(t *testing.T) {
		issues := byRule("She crossed the the bridge.", "repeated-word")
		if len(issues) != 1 {
			t.Fatalf("issues = %+v, want 1", issues)
		}
		if issues[0].message != "Repeated word “the”." {
			t.Errorf("message = %q", issues[0].message)
		}
		if !reflect.DeepEqual(issues[0].replacements, []string{""}) {
			t.Errorf("replacements = %v", issues[0].replacements)
		}
		expectSpans(t, "The the ferry left.", "repeated-word", []string{"the"})
	})

	t.Run("matches across case and contractions", func(t *testing.T) {
		expectSpans(t, "It’s it’s too late.", "repeated-word", []string{"it’s"})
	})

	t.Run("flags had had too, as the source rule does", func(t *testing.T) {
		expectSpans(t, "She had had enough.", "repeated-word", []string{"had"})
	})

	t.Run("leaves distinct neighbors and non-word gaps alone", func(t *testing.T) {
		expectNone(t, "the theory held.", "repeated-word")
		expectNone(t, "He said, said the echo.", "repeated-word")
	})
}

func TestModalAndAgreementRules(t *testing.T) {
	t.Run("modal-of offers have", func(t *testing.T) {
		issues := byRule("You could of warned me.", "modal-of")
		if len(issues) != 1 || issues[0].replacements[0] != "could have" {
			t.Fatalf("issues = %+v", issues)
		}
	})

	t.Run("subject-verb rules", func(t *testing.T) {
		if got := byRule("I is ready.", "subject-verb-i")[0].replacements; !reflect.DeepEqual(got, []string{"I am"}) {
			t.Errorf("I is fix = %v", got)
		}
		if got := byRule("They is late.", "subject-verb-plural")[0].replacements; !reflect.DeepEqual(got, []string{"They are"}) {
			t.Errorf("They is fix = %v", got)
		}
		if got := byRule("She are tired.", "subject-verb-singular")[0].replacements; !reflect.DeepEqual(got, []string{"She is"}) {
			t.Errorf("She are fix = %v", got)
		}
	})

	t.Run("double comparative and irregardless", func(t *testing.T) {
		if got := byRule("It was more better this way.", "double-comparative")[0].replacements; !reflect.DeepEqual(got, []string{"better"}) {
			t.Errorf("more better fix = %v", got)
		}
		issues := byRule("Irregardless, she went.", "irregardless")
		if len(issues) != 1 || issues[0].kind != "style" || issues[0].replacements[0] != "Regardless" {
			t.Errorf("irregardless = %+v", issues)
		}
	})

	t.Run("repeated punctuation reduces to one mark", func(t *testing.T) {
		issues := byRule("Stop!! Now??", "repeated-punctuation")
		if len(issues) != 2 {
			t.Fatalf("issues = %+v, want 2", issues)
		}
		if issues[0].replacements[0] != "!" || issues[1].replacements[0] != "?" {
			t.Errorf("fixes = %v %v", issues[0].replacements, issues[1].replacements)
		}
		expectNone(t, "What?!", "repeated-punctuation")
	})
}

func TestUTF16Offsets(t *testing.T) {
	t.Run("offsets count UTF-16 units past curly quotes", func(t *testing.T) {
		text := "“Leave it.” He said."
		engine := NewEngine()
		resp := engine.LintBlocks(types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: text}}})
		issues := resp.Results[0].Issues
		if len(issues) != 1 || issues[0].Rule != "dialogue-tag-punctuation" {
			t.Fatalf("issues = %+v", issues)
		}
		// “ and ” are one UTF-16 unit each: the match spans ." He said → 9..19.
		if issues[0].From != 9 || issues[0].To != 19 {
			t.Errorf("span = [%d,%d], want [9,19]", issues[0].From, issues[0].To)
		}
	})

	t.Run("an astral character counts as two units", func(t *testing.T) {
		text := "🦀 the the end."
		engine := NewEngine()
		resp := engine.LintBlocks(types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: text}}})
		var found *types.LintIssue
		for i := range resp.Results[0].Issues {
			if resp.Results[0].Issues[i].Rule == "repeated-word" {
				found = &resp.Results[0].Issues[i]
			}
		}
		if found == nil {
			t.Fatalf("no repeated-word issue in %+v", resp.Results[0].Issues)
		}
		// 🦀 is two UTF-16 units, so the second "the" starts at 2+1+4 = 7.
		if found.From != 7 || found.To != 10 {
			t.Errorf("span = [%d,%d], want [7,10]", found.From, found.To)
		}
	})
}

func TestConfigureEpoch(t *testing.T) {
	engine := NewEngine()
	var notified []int64
	engine.SetNotify(func(epoch int64) { notified = append(notified, epoch) })

	engine.Configure(types.AppSettings{GrammarCheckEnabled: true, StyleCheckEnabled: true, SpellCheckEnabled: false})
	first := len(notified) // turning spell off from the default counts once
	engine.Configure(types.AppSettings{GrammarCheckEnabled: true, StyleCheckEnabled: true, SpellCheckEnabled: false})
	if len(notified) != first {
		t.Errorf("no-op configure notified: %v", notified)
	}
	engine.Configure(types.AppSettings{GrammarCheckEnabled: false, StyleCheckEnabled: true, SpellCheckEnabled: false})
	if len(notified) != first+1 {
		t.Errorf("toggle configure notified %d times, want %d", len(notified), first+1)
	}

	engine.SetProjectWords([]string{"Mara Ionescu"})
	if len(notified) != first+2 {
		t.Errorf("project words did not bump the epoch: %v", notified)
	}
	engine.SetProjectWords([]string{"Ionescu Mara"})
	if len(notified) != first+2 {
		t.Errorf("identical project words bumped the epoch: %v", notified)
	}
}

func TestSpellingInLintBlocks(t *testing.T) {
	engine := NewEngine()
	loaded := make(chan int64, 4)
	engine.SetNotify(func(epoch int64) { loaded <- epoch })
	engine.Configure(types.AppSettings{
		GrammarCheckEnabled: true, StyleCheckEnabled: true,
		SpellCheckEnabled: true, SpellLanguage: "en_US",
		CustomDictionary: []string{"Draftline"},
	})
	// The configure bump arrives first; wait until a response says the
	// dictionary is ready.
	req := types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: "The recieve signal from Draftline reached Nelwin."}}}
	for i := 0; i < 4; i++ {
		if engine.LintBlocks(req).SpellReady {
			break
		}
		<-loaded
	}
	resp := engine.LintBlocks(req)
	if !resp.SpellReady {
		t.Fatal("dictionary never became ready")
	}
	spelled := map[string]bool{}
	for _, is := range resp.Results[0].Issues {
		if is.Kind == "spelling" {
			spelled[req.Blocks[0].Text[utf16SpanStart(req.Blocks[0].Text, is.From):utf16SpanStart(req.Blocks[0].Text, is.To)]] = true
		}
	}
	if !spelled["recieve"] || !spelled["Nelwin"] || spelled["Draftline"] {
		t.Errorf("spelling issues = %v, want recieve and Nelwin flagged, Draftline passed", spelled)
	}

	engine.SetProjectWords([]string{"Nelwin Brindle"})
	resp = engine.LintBlocks(req)
	for _, is := range resp.Results[0].Issues {
		if is.Kind != "spelling" {
			continue
		}
		if word := req.Blocks[0].Text[is.From:is.To]; word == "Nelwin" {
			t.Errorf("Nelwin still flagged after SetProjectWords")
		}
	}

	suggestions := engine.SpellSuggest("recieve", 5)
	found := false
	for _, suggestion := range suggestions {
		if suggestion == "receive" {
			found = true
		}
	}
	if !found {
		t.Errorf("SpellSuggest(recieve) = %v, want receive", suggestions)
	}

	// Turning spell checking off frees the dictionary and stops flagging.
	engine.Configure(types.AppSettings{
		GrammarCheckEnabled: true, StyleCheckEnabled: true,
		SpellCheckEnabled: false, SpellLanguage: "en_US",
	})
	resp = engine.LintBlocks(req)
	if resp.SpellReady {
		t.Error("SpellReady should be false after disabling spell check")
	}
	for _, is := range resp.Results[0].Issues {
		if is.Kind == "spelling" {
			t.Errorf("spelling issue survived the toggle: %+v", is)
		}
	}
}

// utf16SpanStart maps a UTF-16 offset back to a byte offset for an
// ASCII-only test string, where they coincide.
func utf16SpanStart(_ string, offset int) int {
	return offset
}

func TestCodexSuggestions(t *testing.T) {
	engine := NewEngine()
	loaded := make(chan int64, 4)
	engine.SetNotify(func(epoch int64) { loaded <- epoch })
	engine.Configure(types.AppSettings{
		GrammarCheckEnabled: true, StyleCheckEnabled: true,
		SpellCheckEnabled: true, SpellLanguage: "en_US",
	})
	req := types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: "ok"}}}
	for i := 0; i < 4; i++ {
		if engine.LintBlocks(req).SpellReady {
			break
		}
		<-loaded
	}
	engine.SetProjectWords([]string{"Glorpashlorp", "Nelwin Brindle"})

	// A near-miss of a codex name suggests the name, ranked first.
	suggestions := engine.SpellSuggest("Gorpshlorp", 5)
	if len(suggestions) == 0 || suggestions[0] != "Glorpashlorp" {
		t.Errorf("SpellSuggest(Gorpshlorp) = %v, want Glorpashlorp first", suggestions)
	}

	// Codex matches rank ahead of dictionary words that are just as close.
	suggestions = engine.SpellSuggest("Nelwyn", 5)
	if len(suggestions) == 0 || suggestions[0] != "Nelwin" {
		t.Errorf("SpellSuggest(Nelwyn) = %v, want Nelwin first", suggestions)
	}

	// Dictionary suggestions still fill the rest of the list, deduplicated.
	suggestions = engine.SpellSuggest("recieve", 5)
	found := false
	for _, suggestion := range suggestions {
		if suggestion == "receive" {
			found = true
		}
	}
	if !found {
		t.Errorf("SpellSuggest(recieve) = %v, want receive", suggestions)
	}
}

func TestSetDozing(t *testing.T) {
	engine := NewEngine()
	loaded := make(chan int64, 8)
	engine.SetNotify(func(epoch int64) { loaded <- epoch })
	engine.Configure(types.AppSettings{
		GrammarCheckEnabled: true, StyleCheckEnabled: true,
		SpellCheckEnabled: true, SpellLanguage: "en_US",
	})
	req := types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: "ok"}}}
	waitReady := func() {
		for i := 0; i < 8; i++ {
			if engine.LintBlocks(req).SpellReady {
				return
			}
			<-loaded
		}
		t.Fatal("dictionary never became ready")
	}
	waitReady()

	// Dozing drops the dictionary without waking clients.
	engine.SetDozing(true)
	if engine.LintBlocks(req).SpellReady {
		t.Error("dictionary survived dozing")
	}
	// Settings pushed while dozing must not reload it.
	engine.Configure(types.AppSettings{
		GrammarCheckEnabled: false, StyleCheckEnabled: true,
		SpellCheckEnabled: true, SpellLanguage: "en_US",
	})
	if engine.LintBlocks(req).SpellReady {
		t.Error("configure reloaded the dictionary while dozing")
	}

	// Waking reloads it and announces readiness through the epoch.
	engine.SetDozing(false)
	waitReady()

	// Waking with spell checking off stays unloaded.
	engine.Configure(types.AppSettings{
		GrammarCheckEnabled: true, StyleCheckEnabled: true,
		SpellCheckEnabled: false, SpellLanguage: "en_US",
	})
	engine.SetDozing(true)
	engine.SetDozing(false)
	if engine.LintBlocks(req).SpellReady {
		t.Error("dictionary loaded on wake despite spell checking being off")
	}
}

// A response must never carry an epoch newer than the configuration it was
// computed against: the client would cache stale results as current, leaving
// codex names flagged until the next invalidation. Regression test for the
// book-open race between the mount lint and the first project-words push.
func TestLintBlocksEpochNeverNewerThanConfig(t *testing.T) {
	engine := NewEngine()
	on := types.AppSettings{GrammarCheckEnabled: true, StyleCheckEnabled: true}
	off := types.AppSettings{GrammarCheckEnabled: false, StyleCheckEnabled: true}
	engine.Configure(on)
	req := types.LintRequest{Blocks: []types.LintBlock{{ID: "b", Text: "i was late."}}}
	if resp := engine.LintBlocks(req); len(resp.Results[0].Issues) == 0 {
		t.Fatal("test sentence carries no grammar issue while grammar is on")
	}

	type sample struct {
		epoch   int64
		flagged bool
	}
	done := make(chan []sample)
	go func() {
		samples := make([]sample, 0, 2000)
		for i := 0; i < 2000; i++ {
			resp := engine.LintBlocks(req)
			flagged := false
			for _, is := range resp.Results[0].Issues {
				if is.Kind != "style" {
					flagged = true
				}
			}
			samples = append(samples, sample{resp.Epoch, flagged})
		}
		done <- samples
	}()
	engine.Configure(off)
	offEpoch := engine.Epoch()
	for _, s := range <-done {
		if s.epoch >= offEpoch && s.flagged {
			t.Fatalf("response stamped epoch %d (grammar turned off at %d) still carries grammar issues", s.epoch, offEpoch)
		}
	}
}
