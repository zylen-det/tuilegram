package frontend

import (
	"image"

	uv "github.com/charmbracelet/ultraviolet"
)

// drawPane draws one rounded pane at rect with an optional title on the top
// border row, returning the pane interaction when id is non-empty.
func drawPane(scr uv.Screen, rect image.Rectangle, title string, focused bool, id string, focus Focus, styles renderStyles) ([]layerInteraction, bool) {
	if rect.Dx() < 2 || rect.Dy() < 2 {
		return nil, false
	}

	borderStyle := styles.UV.Border
	if focused {
		borderStyle = styles.UV.FocusedBorder
	}
	drawRoundedBox(scr, rect, borderStyle)

	var interactions []layerInteraction
	if id != "" {
		interactions = []layerInteraction{{
			ID:    id,
			Rect:  rect,
			Z:     zPane,
			Click: ActionReceived{Action: FocusPane, TargetFocus: focus},
		}}
	}

	if title != "" && rect.Dx() > 4 {
		drawText(scr, rect.Min.X+2, rect.Min.Y, rect.Dx()-3, title, styles.UV.Title)
	}

	return interactions, true
}
