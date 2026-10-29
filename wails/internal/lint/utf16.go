package lint

import "sort"

func isASCII(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			return false
		}
	}
	return true
}

// convertOffsetsToUTF16 rewrites issue byte offsets into UTF-16 code-unit
// offsets in one pass over the text. Editor positions are UTF-16, so this is
// the single conversion chokepoint between Go rules and the editor.
func convertOffsetsToUTF16(text string, issues []issue) {
	if len(issues) == 0 || isASCII(text) {
		return
	}
	offsets := make([]int, 0, len(issues)*2)
	for _, is := range issues {
		offsets = append(offsets, is.from, is.to)
	}
	sort.Ints(offsets)

	converted := make(map[int]int, len(offsets))
	u16 := 0
	next := 0
	for bytePos, r := range text {
		for next < len(offsets) && offsets[next] <= bytePos {
			converted[offsets[next]] = u16
			next++
		}
		if r >= 0x10000 {
			u16 += 2
		} else {
			u16++
		}
	}
	for next < len(offsets) {
		converted[offsets[next]] = u16
		next++
	}

	for i := range issues {
		issues[i].from = converted[issues[i].from]
		issues[i].to = converted[issues[i].to]
	}
}
