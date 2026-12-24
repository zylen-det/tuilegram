package frontend

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// isPrintableASCII reports whether s contains only printable ASCII bytes
// (0x20..0x7e), where byte length equals grapheme and display cell width.
func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			return false
		}
	}
	return true
}

func isASCIIWithNewlines(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if (b < 0x20 && b != '\n') || b >= 0x7f {
			return false
		}
	}
	return true
}

// displayWidth returns the display width in cells of s, treating the text as a
// sequence of grapheme clusters.
func displayWidth(s string) int {
	if isPrintableASCII(s) {
		return len(s)
	}
	return ansi.StringWidth(s)
}

// clipLine normalizes whitespace exactly like the legacy clipSurfaceLine and
// then truncates the value to the given width, appending an ellipsis when
// truncation is required. A width of 1 returns "…" when truncation is needed.
func clipLine(s string, width int) string {
	s = strings.Join(strings.Fields(s), " ")
	if width <= 0 || s == "" {
		return ""
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

// trailingCells returns the trailing portion of s that fits within the given
// width, measured in cells. It never splits a grapheme cluster.
func trailingCells(s string, width int) string {
	if width <= 0 {
		return ""
	}
	total := ansi.StringWidth(s)
	if total <= width {
		return s
	}

	// Walk grapheme clusters from the end, retaining each cluster only while
	// it still fits within the remaining width. This keeps a whole wide
	// grapheme out when the left boundary would fall inside it.
	type cluster struct {
		text  string
		width int
	}
	var clusters []cluster
	remaining := s
	for remaining != "" {
		text, clusterWidth := ansi.FirstGraphemeCluster(remaining, ansi.GraphemeWidth)
		clusters = append(clusters, cluster{text: text, width: clusterWidth})
		remaining = remaining[len(text):]
	}

	// Collect the retained cluster texts from the end, then join them in
	// forward order so the suffix preserves the original cluster sequence.
	var kept []string
	used := 0
	for i := len(clusters) - 1; i >= 0; i-- {
		if used+clusters[i].width > width {
			break
		}
		used += clusters[i].width
		kept = append(kept, clusters[i].text)
	}
	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}
	return strings.Join(kept, "")
}

// wrapText preserves explicit newlines and wraps content to the given width,
// measuring each grapheme cluster. A single cluster wider than the line
// becomes "…" so the line always fits.
func wrapText(s string, width int) []string {
	if width <= 0 || s == "" {
		return nil
	}
	result := make([]string, 0, 2)
	for _, logical := range strings.Split(s, "\n") {
		if logical == "" {
			result = append(result, "")
			continue
		}
		if isPrintableASCII(logical) {
			for len(logical) > width {
				result = append(result, logical[:width])
				logical = logical[width:]
			}
			result = append(result, logical)
			continue
		}
		var line strings.Builder
		used := 0
		remaining := logical
		for remaining != "" {
			cluster, clusterWidth := ansi.FirstGraphemeCluster(remaining, ansi.GraphemeWidth)
			remaining = remaining[len(cluster):]
			if used > 0 && used+clusterWidth > width {
				result = append(result, line.String())
				line.Reset()
				used = 0
			}
			if clusterWidth > width {
				// A single cluster wider than the line cannot fit; emit an
				// ellipsis and continue with the remaining input.
				line.WriteString("…")
				used++
				continue
			}
			line.WriteString(cluster)
			used += clusterWidth
		}
		result = append(result, line.String())
	}
	return result
}

// centeredX returns the left coordinate that centers contentWidth within
// containerWidth.
func centeredX(containerWidth, contentWidth int) int {
	return max(0, (containerWidth-contentWidth)/2)
}
