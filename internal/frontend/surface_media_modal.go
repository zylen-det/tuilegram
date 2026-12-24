package frontend

import (
	"image"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// drawMediaModal draws the media modal directly onto scr and returns the Kitty
// overlay request describing the same content rectangle. Geometry is owned
// entirely by modalSurfaceRectangles; the returned Frame and Content are the
// sole geometry authority for both the text shell and the overlay.
//
// The frame, title, and close always render. Content text is shown only for the
// loading and error shells; a ready modal keeps the text shell empty so the
// Kitty image fills the content rectangle. Outside-frame rectangles are virtual
// close interactions with no visual drawing.
func drawMediaModal(scr uv.Screen, model ViewModel, styles renderStyles) (surfaceResult, overlayRequest) {
	if model.Modal == nil || model.Width <= 0 || model.Height <= 0 {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}, overlayRequest{}
	}
	bounds := image.Rect(0, 0, model.Width, model.Height)
	frame, content := modalSurfaceRectangles(bounds)
	if frame.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}, overlayRequest{}
	}

	request := overlayRequest{
		Path:       model.Modal.Path,
		Bounds:     content,
		Columns:    model.Width,
		Rows:       model.Height,
		SelectedID: int64(model.ActiveChat.ID),
	}
	ready := model.Modal.Path != "" &&
		!model.Modal.Loading &&
		model.Modal.Error == nil &&
		!content.Empty() &&
		model.Width >= minimumWidth &&
		model.Height >= minimumHeight &&
		model.Prompt == nil &&
		model.Focus != FocusAuth
	request.Ready = ready

	drawModalFrame(scr, frame, styles)

	var interactions []layerInteraction

	// Title: at (frame.Min.X+2, frame.Min.Y), clipped strictly before the close
	// cell so it never overwrites the top-right border/close corner.
	titleWidth := frame.Dx() - 4
	if titleWidth > 0 && model.Modal.Title != "" {
		clipped := ansi.Truncate(model.Modal.Title, titleWidth, "")
		if clipped != "" {
			drawText(scr, frame.Min.X+2, frame.Min.Y, titleWidth, clipped, styles.UV.Title)
		}
	}

	// Close control: exact 1-cell at the top-right interior, click Close.
	closeAbs := image.Rect(frame.Max.X-2, frame.Min.Y, frame.Max.X-1, frame.Min.Y+1).
		Intersect(frame)
	if !closeAbs.Empty() {
		drawText(scr, closeAbs.Min.X, closeAbs.Min.Y, closeAbs.Dx(), "×", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "media:close",
			Rect:    closeAbs,
			Z:       zModalControl,
			Click:   ActionReceived{Action: Close},
			Primary: ActionReceived{Action: Close},
		})
	}

	// Outside-frame virtual close interactions: four absolute rectangles covering
	// the viewport around the frame, published as layerInteractions only (no
	// visual Layer). Rect stays absolute.
	outside := []struct {
		id   string
		rect image.Rectangle
	}{
		{"media:outside:top", image.Rect(bounds.Min.X, bounds.Min.Y, bounds.Max.X, frame.Min.Y)},
		{"media:outside:bottom", image.Rect(bounds.Min.X, frame.Max.Y, bounds.Max.X, bounds.Max.Y)},
		{"media:outside:left", image.Rect(bounds.Min.X, frame.Min.Y, frame.Min.X, frame.Max.Y)},
		{"media:outside:right", image.Rect(frame.Max.X, frame.Min.Y, bounds.Max.X, frame.Max.Y)},
	}
	for _, region := range outside {
		region.rect = region.rect.Intersect(bounds)
		if region.rect.Empty() {
			continue
		}
		interactions = append(interactions, layerInteraction{
			ID:      region.id,
			Rect:    region.rect,
			Z:       zModalControl,
			Click:   ActionReceived{Action: Close},
			Virtual: true,
		})
	}

	// Loading/error content shell, all intrinsic single-line text centered within
	// the exact Content rectangle. A ready/path-empty nonloading state adds no
	// content text.
	if !content.Empty() {
		switch {
		case model.Modal.Loading:
			text := "Loading image..."
			textWidth := min(displayWidth(text), content.Dx())
			x := content.Min.X + centeredX(content.Dx(), textWidth)
			y := content.Min.Y + content.Dy()/2
			drawText(scr, x, y, textWidth, text, styles.UV.Muted)
		case model.Modal.Error != nil:
			message := model.Modal.Error.Message
			messageWidth := min(displayWidth(message), content.Dx())
			messageX := content.Min.X + centeredX(content.Dx(), messageWidth)
			y := content.Min.Y + max(0, content.Dy()/2-1)
			drawText(scr, messageX, y, messageWidth, message, styles.UV.Error)

			// Retry: fixed exact visual interaction, clipped/centered within Content.
			retryText := "Retry"
			retryWidth := min(displayWidth(retryText), content.Dx())
			retryY := min(content.Max.Y-1, y+2)
			if retryWidth > 0 && retryY >= content.Min.Y && retryY < content.Max.Y {
				retryX := content.Min.X + centeredX(content.Dx(), retryWidth)
				retryAbs := image.Rect(retryX, retryY, retryX+retryWidth, retryY+1)
				if !retryAbs.Empty() {
					drawText(scr, retryAbs.Min.X, retryAbs.Min.Y, retryAbs.Dx(), retryText, styles.UV.Accent)
					interactions = append(interactions, layerInteraction{
						ID:      "media:retry",
						Rect:    retryAbs,
						Z:       zModalControl,
						Click:   ActionReceived{Action: Retry},
						Primary: ActionReceived{Action: Retry},
					})
				}
			}
		}
	}

	return surfaceResult{
		Rect:         frame,
		Interactions: interactions,
		Cursor:       renderCursor{X: -1, Y: -1},
		IsModal:      true,
	}, request
}
