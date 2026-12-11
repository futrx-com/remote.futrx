package codexharness

import ()

// The adapter's field limit is measured in Unicode characters.
func historyTextBlocks(contentType, text string) []map[string]string {
	var blocks []map[string]string
	start, chars := 0, 0
	for i := range text {
		if chars == maxTurnInputChars {
			blocks = append(blocks, map[string]string{"type": contentType, "text": text[start:i]})
			start, chars = i, 0
		}
		chars++
	}
	if start < len(text) {
		blocks = append(blocks, map[string]string{"type": contentType, "text": text[start:]})
	}
	return blocks
}
