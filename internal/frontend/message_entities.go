package frontend

import (
	"strings"
	"unicode/utf16"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/zylen-det/tuilegram/internal/domain"
)

type messageTextSpan struct {
	text string
	mask uint32
}

// wrapEntityText wraps the original text, not ANSI escapes, so UTF-16 entity
// offsets and grapheme/cell boundaries cannot shift when styling is applied.
func wrapEntityText(text string, entities []domain.TextEntity, width int) []messageRowSpec {
	if text == "" || width <= 0 {
		return nil
	}
	// Reject malformed or split-grapheme ranges rather than styling unrelated
	// text. The conversion includes explicit newlines in the UTF-16 positions.
	ascii := isASCIIWithNewlines(text)
	var boundaries []bool
	position := len(text)
	if !ascii {
		boundaries = make([]bool, len(text)+1)
		boundaries[0] = true
		position = 0
		for rest := text; rest != ""; {
			cluster, _ := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
			for _, r := range cluster {
				position += utf16.RuneLen(r)
			}
			if position < len(boundaries) {
				boundaries[position] = true
			}
			rest = rest[len(cluster):]
		}
	}
	valid := make([]domain.TextEntity, 0, len(entities))
	for _, entity := range entities {
		if entity.Kind == 0 || entity.Offset < 0 || entity.Length <= 0 || entity.Offset > position || entity.Length > position-entity.Offset {
			continue
		}
		if !ascii && (!boundaries[entity.Offset] || !boundaries[entity.Offset+entity.Length]) {
			continue
		}
		valid = append(valid, entity)
	}

	rows := make([]messageRowSpec, 0, 2)
	pos := 0
	for _, logical := range strings.Split(text, "\n") {
		if ascii && isPrintableASCII(logical) {
			if len(logical) == 0 {
				rows = append(rows, messageRowSpec{})
				pos++
				continue
			}
			for len(logical) > 0 {
				chunkLen := min(width, len(logical))
				chunk := logical[:chunkLen]
				logical = logical[chunkLen:]
				row := messageRowSpec{text: chunk}
				if len(valid) == 0 {
					row.spans = []messageTextSpan{{text: chunk, mask: 0}}
				} else {
					var curMask uint32
					spanStart := 0
					for i := 0; i < chunkLen; i++ {
						var mask uint32
						p := pos + i
						for _, entity := range valid {
							if p >= entity.Offset && p < entity.Offset+entity.Length {
								mask |= 1 << entity.Kind
							}
						}
						if i == 0 {
							curMask = mask
						} else if mask != curMask {
							row.spans = append(row.spans, messageTextSpan{text: chunk[spanStart:i], mask: curMask})
							spanStart = i
							curMask = mask
						}
					}
					row.spans = append(row.spans, messageTextSpan{text: chunk[spanStart:chunkLen], mask: curMask})
				}
				rows = append(rows, row)
				pos += chunkLen
			}
			pos++ // newline in the original text
			continue
		}

		var rowText strings.Builder
		var spans []messageTextSpan
		var curSpan strings.Builder
		var curMask uint32
		hasSpan := false
		used := 0
		flushRow := func() {
			if hasSpan {
				spans = append(spans, messageTextSpan{text: curSpan.String(), mask: curMask})
				curSpan.Reset()
				hasSpan = false
			}
			rows = append(rows, messageRowSpec{text: rowText.String(), spans: spans})
			rowText.Reset()
			spans = nil
			used = 0
		}
		for rest := logical; rest != ""; {
			cluster, cells := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth)
			rest = rest[len(cluster):]
			length := 0
			for _, r := range cluster {
				length += utf16.RuneLen(r)
			}
			if used > 0 && used+cells > width {
				flushRow()
			}
			if cells > width {
				cluster, cells = "…", 1
			}
			var mask uint32
			for _, entity := range valid {
				if pos >= entity.Offset && pos+length <= entity.Offset+entity.Length {
					mask |= 1 << entity.Kind
				}
			}
			rowText.WriteString(cluster)
			if hasSpan && curMask == mask {
				curSpan.WriteString(cluster)
			} else {
				if hasSpan {
					spans = append(spans, messageTextSpan{text: curSpan.String(), mask: curMask})
					curSpan.Reset()
				}
				curMask = mask
				curSpan.WriteString(cluster)
				hasSpan = true
			}
			used += cells
			pos += length
		}
		flushRow()
		pos++ // newline in the original text
	}
	return rows
}

func drawEntityRow(scr uv.Screen, x, y, maxWidth int, row messageRowSpec, styles renderStyles) {
	if maxWidth <= 0 {
		return
	}
	base := messageRowUVStyle(row.kind, styles)
	col := 0
	for _, span := range row.spans {
		if col >= maxWidth {
			break
		}
		style := base
		mask := span.mask
		has := func(kind domain.TextEntityKind) bool { return mask&(1<<kind) != 0 }
		if has(domain.EntityBold) {
			style.Attrs |= uv.AttrBold
		}
		if has(domain.EntityItalic) || has(domain.EntityQuote) {
			style.Attrs |= uv.AttrItalic
		}
		if has(domain.EntityUnderline) || has(domain.EntityLink) || has(domain.EntityMention) || has(domain.EntityTag) || has(domain.EntityCommand) {
			style.Underline = uv.UnderlineSingle
		}
		if has(domain.EntityStrikethrough) {
			style.Attrs |= uv.AttrStrikethrough
		}
		if has(domain.EntitySpoiler) {
			style.Attrs |= uv.AttrFaint
		}
		if has(domain.EntityCode) || has(domain.EntityPre) {
			style.Attrs |= uv.AttrReverse
		}
		if has(domain.EntityQuote) || has(domain.EntityLink) || has(domain.EntityMention) || has(domain.EntityTag) || has(domain.EntityCommand) {
			style.Fg = styles.UV.Accent.Fg
		}
		col += drawText(scr, x+col, y, maxWidth-col, span.text, style)
	}
}
