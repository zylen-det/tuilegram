package frontend

import (
	"image"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

type photoSendModalData struct {
	Path string
}

func drawPhotoSendModal(scr uv.Screen, bounds image.Rectangle, data photoSendModalData, styles renderStyles, photoPathView ...string) surfaceResult {
	if bounds.Empty() || bounds.Dx() < 20 || bounds.Dy() < 8 {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	frameWidth := min(56, bounds.Dx())
	frameHeight := min(8, bounds.Dy())

	frameX := bounds.Min.X + (bounds.Dx()-frameWidth)/2
	frameY := bounds.Min.Y + (bounds.Dy()-frameHeight)/2
	frame := image.Rect(frameX, frameY, frameX+frameWidth, frameY+frameHeight).Intersect(bounds)
	if frame.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	drawModalFrame(scr, frame, styles)

	var interactions []layerInteraction

	// Title: literal "Send file" at (frame.Min.X+2, frame.Min.Y), styles.UV.Title, truncated.
	titleText := "Send file"
	titleWidth := frame.Dx() - 4
	if titleWidth > 0 {
		clipped := ansi.Truncate(titleText, titleWidth, "")
		if clipped != "" {
			drawText(scr, frame.Min.X+2, frame.Min.Y, titleWidth, clipped, styles.UV.Title)
		}
	}

	// Close control: absolute cell at [frame.Max.X-2, frame.Min.Y], one cell.
	closeAbs := image.Rect(frame.Max.X-2, frame.Min.Y, frame.Max.X-1, frame.Min.Y+1).Intersect(frame)
	if !closeAbs.Empty() {
		drawText(scr, closeAbs.Min.X, closeAbs.Min.Y, closeAbs.Dx(), "\u00d7", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "photo-send:close",
			Rect:    closeAbs,
			Z:       zModalControl,
			Click:   ActionReceived{Action: Close},
			Primary: ActionReceived{Action: Close},
		})
	}

	// Label: literal "Local media/document path" at (frame.Min.X+2, frame.Min.Y+2), clipped to frame.Dx()-4.
	labelWidth := frame.Dx() - 4
	if labelWidth > 0 {
		label := "Local media/document path"
		clipped := ansi.Truncate(label, labelWidth, "")
		if clipped != "" {
			drawText(scr, frame.Min.X+2, frame.Min.Y+2, labelWidth, clipped, styles.UV.Muted)
		}
	}

	// Input: shared photoSendInputRect geometry, one row.
	inputAbs := photoSendInputRect(bounds)
	inputWidth := max(1, inputAbs.Dx())

	var cursor renderCursor
	if len(photoPathView) > 0 {
		// Production typed injection: content comes only from the clipped Huh
		// View (even when empty); no manual path fallback, no terminal cursor.
		clipped := clipPhotoPathInputView(photoPathView[0], inputWidth)
		if clipped != "" && !inputAbs.Empty() {
			uv.NewStyledString(clipped).Draw(scr, inputAbs)
		}
		cursor = renderCursor{X: -1, Y: -1}
	} else {
		// Standalone/direct compatibility: manual trailing path and absolute cursor.
		visiblePath := trailingCells(data.Path, inputWidth-1)
		if !inputAbs.Empty() {
			drawText(scr, inputAbs.Min.X, inputAbs.Min.Y, inputAbs.Dx(), visiblePath, styles.UV.Panel)
		}
		cursorX := inputAbs.Min.X + displayWidth(visiblePath)
		cursorY := inputAbs.Min.Y
		// Ensure cursor stays inside input rect.
		if cursorX > inputAbs.Max.X-1 {
			cursorX = inputAbs.Max.X - 1
		}
		if cursorX < inputAbs.Min.X {
			cursorX = inputAbs.Min.X
		}
		cursor = renderCursor{X: cursorX, Y: cursorY, Visible: true}
	}
	if !inputAbs.Empty() {
		interactions = append(interactions, layerInteraction{
			ID:   "photo-send:input",
			Rect: inputAbs,
			Z:    zModalControl,
		})
	}

	// Controls at local Y=5 (absolute frame.Min.Y+5).
	const controlsLocalY = 5
	controlsAbsY := frame.Min.Y + controlsLocalY
	if controlsAbsY >= frame.Max.Y-1 {
		return surfaceResult{
			Rect:         frame,
			Interactions: interactions,
			Cursor:       cursor,
			IsModal:      true,
		}
	}

	// Cancel: local rect image.Rect(2,5,10,6), literal "[Cancel]".
	cancelAbs := image.Rect(2, controlsLocalY, 10, controlsLocalY+1).Add(frame.Min).Intersect(frame)
	if !cancelAbs.Empty() {
		drawText(scr, cancelAbs.Min.X, cancelAbs.Min.Y, cancelAbs.Dx(), "[Cancel]", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "photo-send:cancel",
			Rect:    cancelAbs,
			Z:       zModalControl,
			Click:   ActionReceived{Action: Close},
			Primary: ActionReceived{Action: Close},
		})
	}

	// Send: width 6 ending at local frame.Dx()-2.
	sendAbs := image.Rect(frame.Dx()-8, controlsLocalY, frame.Dx()-2, controlsLocalY+1).Add(frame.Min).Intersect(frame)
	if !sendAbs.Empty() {
		sendEnabled := strings.TrimSpace(data.Path) != ""
		if sendEnabled {
			if sendAbs.Dx() >= 6 {
				drawText(scr, sendAbs.Min.X, sendAbs.Min.Y, 6, "[Send]", styles.UV.Accent)
				interactions = append(interactions, layerInteraction{
					ID:      "photo-send:submit",
					Rect:    sendAbs,
					Z:       zModalControl,
					Click:   ActionReceived{Action: PhotoSendSubmit},
					Primary: ActionReceived{Action: PhotoSendSubmit},
				})
			} else {
				drawText(scr, sendAbs.Min.X, sendAbs.Min.Y, sendAbs.Dx(), "[Send]", styles.UV.Muted)
			}
		} else {
			drawText(scr, sendAbs.Min.X, sendAbs.Min.Y, sendAbs.Dx(), "[Send]", styles.UV.Muted)
		}
	}

	return surfaceResult{
		Rect:         frame,
		Interactions: interactions,
		Cursor:       cursor,
		IsModal:      true,
	}
}

// clipPhotoPathInputView reduces an injected Huh Photo path editor View to the
// visible one-row input: it keeps only the exact first line and truncates it
// to width cells with ANSI safety. A non-positive width or empty view yields
// ""; no second or third row may ever appear.
func clipPhotoPathInputView(view string, width int) string {
	if width <= 0 || view == "" {
		return ""
	}
	first := strings.SplitN(view, "\n", 2)[0]
	return ansi.Truncate(first, width, "")
}

// photoSendInputRect computes the Photo send modal input rect from the modal
// frame bounds. Returns the empty rect for frames smaller than the modal
// minimum (Dx<20 or Dy<8). Otherwise the frame is width=min(56,Dx),
// height=min(8,Dy), centered within bounds, then the local input rect
// (2,3,frame.Dx()-2,4) is translated and intersected.
func photoSendInputRect(bounds image.Rectangle) image.Rectangle {
	if bounds.Empty() || bounds.Dx() < 20 || bounds.Dy() < 8 {
		return image.Rectangle{}
	}

	frameWidth := min(56, bounds.Dx())
	frameHeight := min(8, bounds.Dy())

	frameX := bounds.Min.X + (bounds.Dx()-frameWidth)/2
	frameY := bounds.Min.Y + (bounds.Dy()-frameHeight)/2
	frame := image.Rect(frameX, frameY, frameX+frameWidth, frameY+frameHeight).Intersect(bounds)
	if frame.Empty() {
		return image.Rectangle{}
	}

	inputLocal := image.Rect(2, 3, frame.Dx()-2, 4)
	return inputLocal.Add(frame.Min).Intersect(frame)
}
