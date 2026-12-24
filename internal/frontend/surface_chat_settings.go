package frontend

import (
	"image"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func chatSettingsFrame(bounds image.Rectangle) image.Rectangle {
	return centeredSurfaceRectangle(bounds, min(72, bounds.Dx()), min(16, bounds.Dy())).Intersect(bounds)
}

func drawChatSettings(scr uv.Screen, model ViewModel, styles renderStyles, inputView string) surfaceResult {
	settings := model.ChatSettings
	if settings == nil {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	bounds := image.Rect(0, 0, model.Width, model.Height)
	frame := chatSettingsFrame(bounds)
	if frame.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	drawModalFrame(scr, frame, styles)
	var interactions []layerInteraction
	title := chatSettingsTitle(settings)
	if settings.Notice != "" {
		title += " · " + sanitizeDisplayString(settings.Notice)
	}
	if title != "" {
		titleWidth := max(1, frame.Dx()-5)
		drawText(scr, frame.Min.X+2, frame.Min.Y, titleWidth, ansi.Truncate(title, titleWidth, ""), styles.UV.Title)
	}
	closeAbs := image.Rect(frame.Max.X-2, frame.Min.Y, frame.Max.X-1, frame.Min.Y+1).Intersect(frame)
	if !closeAbs.Empty() {
		drawText(scr, closeAbs.Min.X, closeAbs.Min.Y, closeAbs.Dx(), "×", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "chat-settings:close",
			Rect:    closeAbs,
			Z:       zModalControl,
			Click:   ActionReceived{Action: Close},
			Primary: ActionReceived{Action: Close},
		})
	}

	rows := ChatSettingsMenuItems(settings)
	if settings.Mode == ChatSettingsTitleEditor || settings.Mode == ChatSettingsDescriptionEditor {
		label := "Title"
		if settings.Mode == ChatSettingsDescriptionEditor {
			label = "Description"
		}
		drawSettingsHeader(scr, frame, 2, label, styles)
		inputRect := image.Rect(frame.Min.X+2, frame.Min.Y+3, frame.Max.X-2, frame.Min.Y+4)
		view := inputView
		if view == "" {
			value := settings.TitleInput
			if settings.Mode == ChatSettingsDescriptionEditor {
				value = settings.DescriptionInput
			}
			view = sanitizeDisplayString(string(value))
		}
		view = clipPhotoPathInputView(view, inputRect.Dx())
		if view != "" && !inputRect.Empty() {
			if strings.ContainsRune(view, '\x1b') {
				uv.NewStyledString(view).Draw(scr, inputRect)
			} else {
				drawText(scr, inputRect.Min.X, inputRect.Min.Y, inputRect.Dx(), view, styles.UV.Panel)
			}
		}
	}
	startY := 3
	if settings.Mode == ChatSettingsTitleEditor || settings.Mode == ChatSettingsDescriptionEditor {
		startY = 5
	}
	for index, item := range rows {
		y := frame.Min.Y + startY + index
		if y >= frame.Max.Y-1 {
			break
		}
		row := image.Rect(frame.Min.X+1, y, frame.Max.X-1, y+1)
		if item.Header {
			drawSettingsHeader(scr, frame, startY+index, item.Label, styles)
			continue
		}
		selected := index == settings.Selected
		style := styles.UV.Panel
		if selected {
			style = styles.UV.Selected
		}
		drawFilledRect(scr, row, style)
		interactions = append(interactions, layerInteraction{
			ID:      "chat-settings:row:" + itoa(index),
			Rect:    row,
			Z:       zModalRow,
			Click:   item.Action,
			ListRow: true,
			Primary: item.Action,
		})
		labelWidth := max(1, row.Dx()-2)
		drawText(scr, row.Min.X+1, row.Min.Y, labelWidth, ansi.Truncate(item.Label, labelWidth, ""), style)
	}
	if settings.Loading {
		drawSettingsHeader(scr, frame, frame.Dy()-2, "Loading chat settings...", styles)
	} else if settings.Working {
		drawSettingsHeader(scr, frame, frame.Dy()-2, "Saving...", styles)
	} else if settings.Error != nil {
		drawSettingsHeader(scr, frame, frame.Dy()-2, settings.Error.Message, styles)
	}
	return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}, IsModal: true}
}

func drawSettingsHeader(scr uv.Screen, frame image.Rectangle, y int, label string, styles renderStyles) {
	if y < 0 || y >= frame.Dy()-1 || label == "" {
		return
	}
	width := max(1, frame.Dx()-4)
	drawText(scr, frame.Min.X+2, frame.Min.Y+y, width, ansi.Truncate(sanitizeDisplayString(label), width, ""), styles.UV.Muted)
}

func chatSettingsTitle(settings *ChatSettingsState) string {
	switch settings.Mode {
	case ChatSettingsTitleEditor:
		return "Edit title"
	case ChatSettingsDescriptionEditor:
		return "Edit description"
	case ChatSettingsSlowModeMenu:
		return "Slow mode"
	default:
		return "Chat settings"
	}
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	buf := [20]byte{}
	index := len(buf)
	for value > 0 {
		index--
		buf[index] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[index:])
}
