package frontend

import (
	"image"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

var asciiCellStrings = func() [128]string {
	var table [128]string
	for i := 0; i < 128; i++ {
		table[i] = string(byte(i))
	}
	return table
}()

// drawFilledRect fills every cell in rect with a space using style.
func drawFilledRect(scr uv.Screen, rect image.Rectangle, style uv.Style) {
	if rect.Empty() {
		return
	}
	cell := uv.Cell{Content: " ", Width: 1, Style: style}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			c := cell
			scr.SetCell(x, y, &c)
		}
	}
}

// drawText writes plain text at (x, y) clipped to maxWidth cells without
// padding trailing cells.
func drawText(scr uv.Screen, x, y, maxWidth int, text string, style uv.Style) int {
	if maxWidth <= 0 || text == "" {
		return 0
	}
	if isPrintableASCII(text) {
		limit := min(len(text), maxWidth)
		for i := 0; i < limit; i++ {
			cell := uv.Cell{Content: asciiCellStrings[text[i]], Width: 1, Style: style}
			scr.SetCell(x+i, y, &cell)
		}
		return limit
	}
	col := 0
	for text != "" && col < maxWidth {
		cluster, w := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
		text = text[len(cluster):]
		if w <= 0 {
			continue
		}
		if col+w > maxWidth {
			break
		}
		cell := uv.Cell{Content: cluster, Width: w, Style: style}
		scr.SetCell(x+col, y, &cell)
		col += w
	}
	return col
}

// drawLine writes plain text at (x, y) clipped to width cells, filling the
// full width when style carries a background color.
func drawLine(scr uv.Screen, x, y, width int, text string, style uv.Style) {
	if width <= 0 {
		return
	}
	if style.Bg != nil {
		drawFilledRect(scr, image.Rect(x, y, x+width, y+1), style)
	}
	drawText(scr, x, y, width, text, style)
}

// drawRoundedBox draws a rounded border around rect using borderStyle without
// filling the interior.
func drawRoundedBox(scr uv.Screen, rect image.Rectangle, borderStyle uv.Style) {
	if rect.Dx() < 2 || rect.Dy() < 2 {
		return
	}
	x0, y0 := rect.Min.X, rect.Min.Y
	x1, y1 := rect.Max.X-1, rect.Max.Y-1

	topLeft := uv.Cell{Content: "╭", Width: 1, Style: borderStyle}
	topRight := uv.Cell{Content: "╮", Width: 1, Style: borderStyle}
	bottomLeft := uv.Cell{Content: "╰", Width: 1, Style: borderStyle}
	bottomRight := uv.Cell{Content: "╯", Width: 1, Style: borderStyle}
	horiz := uv.Cell{Content: "─", Width: 1, Style: borderStyle}
	vert := uv.Cell{Content: "│", Width: 1, Style: borderStyle}

	scr.SetCell(x0, y0, &topLeft)
	scr.SetCell(x1, y0, &topRight)
	scr.SetCell(x0, y1, &bottomLeft)
	scr.SetCell(x1, y1, &bottomRight)

	for x := x0 + 1; x < x1; x++ {
		h1 := horiz
		h2 := horiz
		scr.SetCell(x, y0, &h1)
		scr.SetCell(x, y1, &h2)
	}
	for y := y0 + 1; y < y1; y++ {
		v1 := vert
		v2 := vert
		scr.SetCell(x0, y, &v1)
		scr.SetCell(x1, y, &v2)
	}
}

// drawModalFrame fills frame with styles.UV.Panel and draws a focused rounded
// border when frame is at least 3x3.
func drawModalFrame(scr uv.Screen, frame image.Rectangle, styles renderStyles) {
	drawFilledRect(scr, frame, styles.UV.Panel)
	if frame.Dx() >= 3 && frame.Dy() >= 3 {
		drawRoundedBox(scr, frame, styles.UV.FocusedBorder)
	}
}
