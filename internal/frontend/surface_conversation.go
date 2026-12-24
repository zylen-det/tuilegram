package frontend

import (
	"image"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// drawConversation draws the conversation pane (border, title, info control,
// history, composer, and optional command menu) directly onto scr.
func drawConversation(
	scr uv.Screen,
	model ViewModel,
	location *time.Location,
	styles renderStyles,
	composerView ...string,
) surfaceResult {
	rect := model.Layout.Conversation.Intersect(image.Rect(0, 0, model.Width, model.Height))
	if rect.Dx() < 2 || rect.Dy() < 2 {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	title := model.ActiveChat.Title
	if title == "" {
		title = "Conversation"
	}
	if model.ActiveTopicKnown {
		topicName := model.ActiveTopic.Name
		if topicName == "" {
			topicName = "Topic"
		}
		title += " › " + topicName
	}

	interactions, ok := drawPane(
		scr,
		rect,
		title,
		model.Focus == FocusConversation || model.Focus == FocusComposer,
		"pane:conversation",
		FocusConversation,
		styles,
	)
	if !ok {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	if model.ActiveChat.ID != 0 && !model.DetailsOpen && rect.Dx() >= 3 {
		infoRect := image.Rect(rect.Max.X-2, rect.Min.Y, rect.Max.X-1, rect.Min.Y+1)
		drawText(scr, infoRect.Min.X, infoRect.Min.Y, 1, "ⓘ", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "conversation:info",
			Rect:    infoRect,
			Z:       zControl,
			Click:   ActionReceived{Action: ToggleDetails},
			Primary: ActionReceived{Action: ToggleDetails},
		})
	}

	inner := image.Rect(rect.Min.X+1, rect.Min.Y+1, rect.Max.X-1, rect.Max.Y-1)
	if inner.Empty() {
		return surfaceResult{
			Rect:         rect,
			Interactions: interactions,
			Cursor:       renderCursor{X: -1, Y: -1},
		}
	}

	composerRect := composerSurfaceRect(model)
	historyRect := image.Rect(inner.Min.X, inner.Min.Y, inner.Max.X, composerRect.Min.Y)

	if composerRect.Empty() {
		return surfaceResult{
			Rect:         rect,
			Interactions: interactions,
			Cursor:       renderCursor{X: -1, Y: -1},
		}
	}

	if model.ActiveChat.ID == 0 {
		if !historyRect.Empty() {
			text := "No conversation"
			textWidth := min(historyRect.Dx(), displayWidth(text))
			xAbs := historyRect.Min.X + centeredX(historyRect.Dx(), textWidth)
			yAbs := historyRect.Min.Y + historyRect.Dy()/2
			drawText(scr, xAbs, yAbs, textWidth, text, styles.UV.Muted)
		}
		drawComposer(scr, model, composerRect, styles, composerView...)
		return surfaceResult{
			Rect:         rect,
			Interactions: interactions,
			Cursor:       renderCursor{X: -1, Y: -1},
		}
	}

	history := drawHistory(scr, model, historyRect, location, styles)
	interactions = append(interactions, history.Interactions...)

	composer := drawComposer(scr, model, composerRect, styles, composerView...)
	interactions = append(interactions, composer.Interactions...)

	commandMenu := drawCommandMenu(scr, model, historyRect, composerRect, styles)
	inline := history.Inline
	if !commandMenu.Rect.Empty() {
		interactions = append(interactions, commandMenu.Interactions...)
		inline = clipInlinePlacementsWithOverlay(inline, historyRect, commandMenu.Rect)
	}

	return surfaceResult{
		Rect:         rect,
		Interactions: interactions,
		Cursor:       composer.Cursor,
		Inline:       inline,
	}
}
