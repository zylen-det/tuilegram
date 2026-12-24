package frontend

import (
	"image"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// drawComposer draws the composer surface directly onto scr within rect.
func drawComposer(
	scr uv.Screen,
	model ViewModel,
	rect image.Rectangle,
	styles renderStyles,
	composerView ...string,
) surfaceResult {
	composerStr := composerTextView(composerView)

	rect = rect.Intersect(image.Rect(0, 0, model.Width, model.Height))
	if rect.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	width := rect.Dx()
	height := rect.Dy()
	interactive := model.ActiveChat.ID != 0 && model.ActiveChat.CanSend

	var interactions []layerInteraction
	if interactive {
		interactions = append(interactions, layerInteraction{
			ID:    "composer",
			Rect:  rect,
			Z:     zPaneBackground,
			Click: ActionReceived{Action: FocusPane, TargetFocus: FocusComposer},
		})
	}

	if model.ActiveChat.ID == 0 {
		return surfaceResult{
			Rect:         rect,
			Interactions: interactions,
			Cursor:       renderCursor{X: -1, Y: -1},
		}
	}

	if !model.ActiveChat.CanSend || (model.ActiveTopicKnown && model.ActiveTopic.IsClosed) {
		if width > 1 && height > 0 {
			y := rect.Min.Y + min(1, height-1)
			drawText(scr, rect.Min.X+1, y, width-1, "Read-only", styles.UV.Muted)
		}
		return surfaceResult{
			Rect:         rect,
			Interactions: interactions,
			Cursor:       renderCursor{X: -1, Y: -1},
		}
	}

	contentTop := 0

	if model.ReplyTarget != nil && model.ReplyTarget.ChatID == model.ActiveChat.ID && contentTop < height {
		cancelX := max(0, width-displayWidth(cancelText)-1)
		if cancelX > 1 {
			banner := "Reply to " + model.ReplyTarget.Sender + ": " + model.ReplyTarget.Preview
			drawText(scr, rect.Min.X+1, rect.Min.Y+contentTop, cancelX-1, banner, styles.UV.Muted)
		}
		cancelRect := image.Rect(rect.Min.X+cancelX, rect.Min.Y+contentTop, min(rect.Max.X, rect.Min.X+cancelX+displayWidth(cancelText)), rect.Min.Y+contentTop+1).
			Intersect(image.Rect(rect.Min.X, rect.Min.Y+contentTop, rect.Max.X, rect.Min.Y+contentTop+1))
		if !cancelRect.Empty() {
			drawText(scr, cancelRect.Min.X, cancelRect.Min.Y, cancelRect.Dx(), cancelText, styles.UV.Accent)
			interactions = append(interactions, layerInteraction{
				ID:      "composer:cancel-reply",
				Rect:    cancelRect,
				Z:       zControl,
				Click:   ActionReceived{Action: CancelReply},
				Primary: ActionReceived{Action: CancelReply},
			})
		}
		contentTop++
	}

	if model.EditTarget != nil && model.EditTarget.ChatID == model.ActiveChat.ID && contentTop < height {
		cancelX := max(0, width-displayWidth(cancelText)-1)
		if cancelX > 1 {
			drawText(scr, rect.Min.X+1, rect.Min.Y+contentTop, cancelX-1, "Editing message", styles.UV.Muted)
		}
		cancelRect := image.Rect(rect.Min.X+cancelX, rect.Min.Y+contentTop, min(rect.Max.X, rect.Min.X+cancelX+displayWidth(cancelText)), rect.Min.Y+contentTop+1).
			Intersect(image.Rect(rect.Min.X, rect.Min.Y+contentTop, rect.Max.X, rect.Min.Y+contentTop+1))
		if !cancelRect.Empty() {
			drawText(scr, cancelRect.Min.X, cancelRect.Min.Y, cancelRect.Dx(), cancelText, styles.UV.Accent)
			interactions = append(interactions, layerInteraction{
				ID:      "composer:cancel-edit",
				Rect:    cancelRect,
				Z:       zControl,
				Click:   ActionReceived{Action: CancelEdit},
				Primary: ActionReceived{Action: CancelEdit},
			})
		}
		contentTop++
		if model.EditTarget.Error != nil && contentTop < height-1 {
			if width > 1 {
				drawText(scr, rect.Min.X+1, rect.Min.Y+contentTop, width-1, "Edit failed", styles.UV.Error)
			}
			contentTop++
		}
	}

	controls := composerControls(width, interactive)
	sendY := rect.Min.Y + height - 1
	sendRect := image.Rect(rect.Min.X+controls.sendX, sendY, min(rect.Max.X, rect.Min.X+controls.sendX+displayWidth(sendText)), sendY+1).
		Intersect(rect)
	if !sendRect.Empty() {
		drawText(scr, sendRect.Min.X, sendRect.Min.Y, sendRect.Dx(), sendText, styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "composer:send",
			Rect:    sendRect,
			Z:       zControl,
			Click:   ActionReceived{Action: ComposerSubmit},
			Primary: ActionReceived{Action: ComposerSubmit},
		})
	}

	if controls.hasPhoto {
		photoRect := image.Rect(rect.Min.X+controls.photoX, sendY, rect.Min.X+controls.photoX+displayWidth(photoText), sendY+1)
		drawText(scr, photoRect.Min.X, photoRect.Min.Y, photoRect.Dx(), photoText, styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "composer:photo",
			Rect:    photoRect,
			Z:       zControl,
			Click:   ActionReceived{Action: OpenPhotoSend},
			Primary: ActionReceived{Action: OpenPhotoSend},
		})
	}
	if controls.hasSticker {
		stickerRect := image.Rect(rect.Min.X+controls.stickerX, sendY, rect.Min.X+controls.stickerX+displayWidth(stickerText), sendY+1)
		drawText(scr, stickerRect.Min.X, stickerRect.Min.Y, stickerRect.Dx(), stickerText, styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "composer:sticker",
			Rect:    stickerRect,
			Z:       zControl,
			Click:   ActionReceived{Action: OpenStickerPicker},
			Primary: ActionReceived{Action: OpenStickerPicker},
		})
	}

	textRect := composerTextRect(model, rect)
	if composerStr != "" && !textRect.Empty() {
		clipped := clipComposerTextView(composerStr, textRect.Dx(), textRect.Dy())
		if clipped != "" {
			uv.NewStyledString(clipped).Draw(scr, textRect)
		}
	}

	return surfaceResult{
		Rect:         rect,
		Interactions: interactions,
		Cursor:       renderCursor{X: -1, Y: -1},
	}
}

func composerTextView(composerView []string) string {
	if len(composerView) == 0 {
		return ""
	}
	return composerView[0]
}

func clipComposerTextView(view string, width, height int) string {
	if view == "" || width <= 0 || height <= 0 {
		return ""
	}
	rows := strings.Split(view, "\n")
	if len(rows) > height {
		rows = rows[:height]
	}
	for i, row := range rows {
		rows[i] = ansi.Truncate(row, width, "")
	}
	return strings.Join(rows, "\n")
}

const (
	cancelText  = "[Cancel]"
	sendText    = "[Send]"
	photoText   = "[Photo]"
	stickerText = "[Sticker]"
)
