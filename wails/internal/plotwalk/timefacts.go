package plotwalk

import (
	"fmt"
	"strconv"
	"strings"

	"draftline/internal/types"
)

// The time producer: clock readings, dayparts, and relative movements, each
// its own fact type so the timeline can treat "14:05" and "two hours later"
// differently. Quoted speech counts — characters state the time too — but
// carries the speaker as subject when attribution is strong enough.

func timeFacts(ctx *chapterContext) []types.Fact {
	var facts []types.Fact
	for i, sent := range ctx.sents {
		for _, match := range clockRe.FindAllStringSubmatchIndex(sent.Text, -1) {
			raw := sent.Text[match[0]:match[1]]
			facts = append(facts, ctx.fact("time.clock", i, sent.Start+match[0], sent.Start+match[1],
				timeSubject(ctx, i, match[0], match[1]), normalizeClock(sent.Text, match), raw, "lexicon:clock", .9))
		}
		for _, match := range relativeTimeRe.FindAllStringIndex(sent.Text, -1) {
			raw := sent.Text[match[0]:match[1]]
			facts = append(facts, ctx.fact("time.relative", i, sent.Start+match[0], sent.Start+match[1],
				timeSubject(ctx, i, match[0], match[1]), strings.ToLower(raw), "", "lexicon:relative-time", .85))
		}
		for _, match := range daypartRe.FindAllStringIndex(sent.Text, -1) {
			raw := sent.Text[match[0]:match[1]]
			facts = append(facts, ctx.fact("time.daypart", i, sent.Start+match[0], sent.Start+match[1],
				timeSubject(ctx, i, match[0], match[1]), strings.ToLower(raw), "", "lexicon:daypart", .8))
		}
	}
	return facts
}

// timeSubject attributes a quoted time statement to its speaker; narration
// time facts have no subject.
func timeSubject(ctx *chapterContext, sentIdx, start, end int) []string {
	if !ctx.quoted(sentIdx, start, end) {
		return nil
	}
	if speaker, ok := ctx.speakerOf[sentIdx]; ok {
		return []string{speaker}
	}
	return nil
}

// normalizeClock renders a clock match as 24-hour HH:MM when a meridiem is
// present, otherwise as the zero-padded literal reading.
func normalizeClock(text string, match []int) string {
	hour, _ := strconv.Atoi(text[match[2]:match[3]])
	minute, _ := strconv.Atoi(text[match[4]:match[5]])
	if hour > 23 || minute > 59 {
		return text[match[0]:match[1]]
	}
	if match[6] >= 0 {
		meridiem := strings.ToLower(text[match[6]:match[7]])
		if meridiem == "p" && hour < 12 {
			hour += 12
		}
		if meridiem == "a" && hour == 12 {
			hour = 0
		}
	}
	return fmt.Sprintf("%02d:%02d", hour, minute)
}
