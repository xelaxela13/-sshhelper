package main

import "strconv"

func visibleRange(cursor, total, limit int) (int, int) {
	start := 0
	if total > limit {
		start = cursor - limit/2
		if start < 0 {
			start = 0
		}
		if start+limit > total {
			start = total - limit
		}
	}
	end := start + limit
	if end > total {
		end = total
	}
	return start, end
}

func truncateColumn(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max-3] + "..."
}

func lineNumberWidth(maxLine int) int {
	width := len(strconv.Itoa(maxLine))
	if width < len("LINE") {
		return len("LINE")
	}
	return width
}
