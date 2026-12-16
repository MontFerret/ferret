package source

func SkipWhitespaceForward(content string, offset int) int {
	for offset < len(content) {
		ch := content[offset]

		if ch != ' ' && ch != '\t' && ch != '\n' && ch != '\r' {
			break
		}

		offset++
	}

	return offset
}

func SkipHorizontalWhitespaceForward(content string, offset int) int {
	for offset < len(content) {
		ch := content[offset]

		// Skip spaces and tabs only; do NOT cross line breaks
		if ch != ' ' && ch != '\t' {
			break
		}

		offset++
	}

	return offset
}

// computeVisualOffset converts a 1-based byte column in line to a display column.
// Each rune takes one cell and tabs advance to the next multiple of four.
func computeVisualOffset(line string, column int) int {
	offset := 0
	tabWidth := 4

	for i, r := range line {
		if i >= column-1 {
			break
		}

		if r == '\t' {
			offset += tabWidth - (offset % tabWidth)
		} else {
			offset += 1
		}
	}

	return offset
}
