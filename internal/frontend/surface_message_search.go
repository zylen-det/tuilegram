package frontend

import (
	"fmt"
	"image"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func messageSearchFrame(bounds image.Rectangle) image.Rectangle {
	if bounds.Empty() {
		return image.Rectangle{}
	}
	width := min(64, bounds.Dx())
	height := min(8, bounds.Dy())
	return centeredSurfaceRectangle(bounds, width, height).Intersect(bounds)
}

func messageSearchInputRect(bounds image.Rectangle) image.Rectangle {
	frame := messageSearchFrame(bounds)
	if frame.Dx() < 6 || frame.Dy() < 5 {
		return image.Rectangle{}
	}
	return image.Rect(frame.Min.X+2, frame.Min.Y+3, frame.Max.X-2, frame.Min.Y+4)
}

func drawMessageSearch(scr uv.Screen, model ViewModel, location *time.Location, styles renderStyles, searchInputView string) surfaceResult {
	if model.MessageSearch == nil {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	if !model.MessageSearch.Submitted || model.Focus == FocusSearchInput {
		return drawMessageSearchInput(scr, image.Rect(0, 0, model.Width, model.Height), model.MessageSearch, styles, searchInputView)
	}
	rows := displayedMessageSearchRows(model, location)
	bounds := image.Rect(0, 0, model.Width, model.Height)
	width := messageSearchFrame(bounds).Dx()
	return drawListModalWidth(scr, bounds, "Search messages", rows, styles, width)
}

// displayedMessageSearchRows is the single row source for a submitted message
// search modal: the result/informational rows built by messageSearchRows
// reduced to the window that actually reaches the frame. The renderer and the
// keyboard/mouse routing both read these rows, so geometry, interaction, and
// paint always describe the same displayed rows.
func displayedMessageSearchRows(model ViewModel, location *time.Location) []modalRowSpec {
	if model.MessageSearch == nil {
		return nil
	}
	rows := messageSearchRows(model, location)
	return windowMessageSearchRows(rows, model.MessageSearch.Selected, max(1, model.Height-5))
}

func drawMessageSearchInput(scr uv.Screen, bounds image.Rectangle, search *MessageSearchState, styles renderStyles, inputView string) surfaceResult {
	frame := messageSearchFrame(bounds)
	if frame.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	drawModalFrame(scr, frame, styles)
	var interactions []layerInteraction
	title := ansi.Truncate("Search messages", max(0, frame.Dx()-4), "")
	if title != "" {
		drawText(scr, frame.Min.X+2, frame.Min.Y, frame.Dx()-4, title, styles.UV.Title)
	}
	closeAbs := image.Rect(frame.Max.X-2, frame.Min.Y, frame.Max.X-1, frame.Min.Y+1).Intersect(frame)
	if !closeAbs.Empty() {
		drawText(scr, closeAbs.Min.X, closeAbs.Min.Y, closeAbs.Dx(), "×", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "search:close",
			Rect:    closeAbs,
			Z:       zModalControl,
			Click:   ActionReceived{Action: Close},
			Primary: ActionReceived{Action: Close},
		})
	}
	label := ansi.Truncate("Query", max(0, frame.Dx()-4), "")
	if label != "" {
		drawText(scr, frame.Min.X+2, frame.Min.Y+2, frame.Dx()-4, label, styles.UV.Muted)
	}
	inputAbs := messageSearchInputRect(bounds)
	if !inputAbs.Empty() {
		view := inputView
		if view == "" {
			view = string(search.Input)
		}
		view = clipPhotoPathInputView(view, inputAbs.Dx())
		if view != "" {
			if strings.ContainsRune(view, '\x1b') {
				uv.NewStyledString(view).Draw(scr, inputAbs)
			} else {
				drawText(scr, inputAbs.Min.X, inputAbs.Min.Y, inputAbs.Dx(), view, styles.UV.Panel)
			}
		}
		interactions = append(interactions, layerInteraction{
			ID:   "search:input",
			Rect: inputAbs,
			Z:    zModalControl,
		})
	}
	buttonAbs := image.Rect(frame.Max.X-10, frame.Max.Y-3, frame.Max.X-2, frame.Max.Y-2).Intersect(frame)
	enabled := strings.TrimSpace(string(search.Input)) != ""
	buttonStyle := styles.UV.Muted
	buttonAction := ActionReceived{}
	if enabled {
		buttonStyle = styles.UV.Accent
		buttonAction = ActionReceived{Action: SubmitMessageSearch}
	}
	if !buttonAbs.Empty() {
		drawText(scr, buttonAbs.Min.X, buttonAbs.Min.Y, buttonAbs.Dx(), "[Search]", buttonStyle)
		interactions = append(interactions, layerInteraction{
			ID:      "search:submit",
			Rect:    buttonAbs,
			Z:       zModalControl,
			Click:   buttonAction,
			Primary: buttonAction,
		})
	}
	return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}, IsModal: true}
}

func messageSearchRows(model ViewModel, location *time.Location) []modalRowSpec {
	search := model.MessageSearch
	if search == nil {
		return nil
	}
	rows := make([]modalRowSpec, 0, len(search.Results)+1)
	for index, message := range search.Results {
		rows = append(rows, modalRowSpec{
			ID:       fmt.Sprintf("search:%d", message.ID),
			Label:    messageSearchResultLabel(message.SenderName, message.SentAt, message.DisplayText(), location),
			Selected: index == search.Selected,
			Action:   ActionReceived{Action: SelectMessage, ChatID: search.ChatID, MessageID: message.ID},
		})
	}
	switch {
	case search.Loading && search.JumpMessageID != 0:
		rows = append(rows, modalRowSpec{Label: "Opening result..."})
	case search.Loading:
		rows = append(rows, modalRowSpec{Label: "Searching..."})
	case search.Error != nil:
		rows = append(rows, modalRowSpec{Label: search.Error.Message})
	case len(search.Results) == 0:
		rows = append(rows, modalRowSpec{Label: "No messages found"})
	}
	return rows
}

func windowMessageSearchRows(rows []modalRowSpec, selected, capacity int) []modalRowSpec {
	if capacity <= 0 || len(rows) <= capacity {
		return rows
	}
	start := max(0, selected-capacity+1)
	start = min(start, len(rows)-capacity)
	return rows[start : start+capacity]
}

func messageSearchResultLabel(sender string, sentAt time.Time, text string, location *time.Location) string {
	if location == nil {
		location = time.Local
	}
	sender = sanitizeDisplayString(sender)
	if sender == "" {
		sender = "Unknown"
	}
	text = sanitizeDisplayString(text)
	if text == "" {
		text = "[Unsupported]"
	}
	return fmt.Sprintf("%s · %s · %s", sender, sentAt.In(location).Format("Jan 02 15:04"), text)
}
