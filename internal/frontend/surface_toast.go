package frontend

import (
	"fmt"
	"image"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/zylen-det/tuilegram/internal/domain"
	"github.com/zylen-det/tuilegram/internal/frontend/components"
)

// drawToast draws the floating toast notification directly onto scr.
func drawToast(scr uv.Screen, model ViewModel, styles renderStyles) {
	bounds := image.Rect(0, 0, model.Width, model.Height)
	if model.Toast == nil || bounds.Empty() {
		return
	}

	text := model.Toast.Message
	if model.Toast.Kind != "" {
		text = fmt.Sprintf("[%s] %s", model.Toast.Kind, text)
	}

	layout := (components.Toast{Text: text}).Layout(bounds)
	if layout.Frame.Empty() {
		return
	}

	drawFilledRect(scr, layout.Frame, styles.UV.Panel)
	if layout.Frame.Dx() >= 3 && layout.Frame.Dy() >= 3 {
		drawRoundedBox(scr, layout.Frame, styles.UV.Border)
	}

	contentWidth := layout.Content.Dx()
	if contentWidth > 0 && text != "" {
		style := styles.UV.Warning
		if model.Toast.Kind == domain.ErrorInternal || model.Toast.Kind == domain.ErrorStorage {
			style = styles.UV.Error
		}
		drawText(scr, layout.Content.Min.X, layout.Content.Min.Y, contentWidth, text, style)
	}
}
