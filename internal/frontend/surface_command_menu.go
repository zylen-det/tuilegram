package frontend

import (
	"fmt"
	"image"

	uv "github.com/charmbracelet/ultraviolet"
)

// drawCommandMenu draws the non-modal completion list over the bottom of the
// conversation history, immediately above the composer.
func drawCommandMenu(scr uv.Screen, model ViewModel, historyRect, composerRect image.Rectangle, styles renderStyles) surfaceResult {
	menu := model.CommandMenu
	if menu == nil || historyRect.Empty() || composerRect.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	rowCount := len(menu.Candidates)
	if menu.Loading || menu.Error != nil {
		rowCount = 1
	}
	if rowCount == 0 {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	visibleRows := min(CommandMenuVisibleRows, rowCount, max(0, historyRect.Dy()-2))
	if visibleRows < 1 {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	height := visibleRows + 2
	frame := image.Rect(composerRect.Min.X, composerRect.Min.Y-height, composerRect.Max.X, composerRect.Min.Y).
		Intersect(historyRect)
	if frame.Dx() < 4 || frame.Dy() < 3 {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	visibleRows = frame.Dy() - 2

	drawFilledRect(scr, frame, styles.UV.Panel)
	drawRoundedBox(scr, frame, styles.UV.FocusedBorder)

	titleWidth := max(0, frame.Dx()-6)
	if titleWidth > 0 {
		drawText(scr, frame.Min.X+2, frame.Min.Y, titleWidth, "Commands", styles.UV.Title)
	}

	request := func(action Action) ActionReceived {
		return ActionReceived{Action: action}
	}
	interactions := []layerInteraction{{
		ID: "command-menu", Rect: frame, Z: zCommandMenuFrame, Virtual: true,
		WheelUp: request(CommandMenuPrevious), WheelDown: request(CommandMenuNext),
	}}
	innerWidth := max(0, frame.Dx()-2)
	if menu.Loading {
		drawText(scr, frame.Min.X+1, frame.Min.Y+1, innerWidth, "Loading commands…", styles.UV.Muted)
		return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}}
	}
	if menu.Error != nil {
		drawText(scr, frame.Min.X+1, frame.Min.Y+1, innerWidth, "Commands unavailable", styles.UV.Muted)
		return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}}
	}

	first := max(0, min(menu.First, max(0, len(menu.Candidates)-visibleRows)))
	if menu.Selected < first {
		first = menu.Selected
	}
	if menu.Selected >= first+visibleRows {
		first = menu.Selected - visibleRows + 1
	}
	last := min(len(menu.Candidates), first+visibleRows)
	for index := first; index < last; index++ {
		rowY := frame.Min.Y + index - first + 1
		command := menu.Candidates[index]
		label := command.Invocation()
		if command.Description != "" {
			label += "  " + command.Description
		}
		style := styles.UV.Panel
		prefix := "  "
		if index == menu.Selected {
			style = styles.UV.Selected
			prefix = "› "
		}
		drawLine(scr, frame.Min.X+1, rowY, innerWidth, prefix+label, style)
		rowRect := image.Rect(frame.Min.X+1, rowY, frame.Max.X-1, rowY+1)
		action := ActionReceived{Action: CommandMenuActivate, ChatID: menu.ChatID, CommandIndex: index}
		interactions = append(interactions, layerInteraction{
			ID:        fmt.Sprintf("command-menu:%d", index),
			Rect:      rowRect,
			Z:         zCommandMenuRow,
			Click:     action,
			ListRow:   true,
			WheelUp:   request(CommandMenuPrevious),
			WheelDown: request(CommandMenuNext),
			Primary:   action,
		})
	}

	return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}}
}
