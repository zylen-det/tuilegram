package frontend

import (
	"image"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/zylen-det/tuilegram/internal/domain"
	"github.com/zylen-det/tuilegram/internal/media/thumbnail"
)

// drawHistory draws the conversation history surface directly onto scr
// within rect and returns its absolute interactions and inline placements.
func drawHistory(
	scr uv.Screen,
	model ViewModel,
	rect image.Rectangle,
	location *time.Location,
	styles renderStyles,
) surfaceResult {
	viewport := image.Rect(0, 0, model.Width, model.Height)
	rect = rect.Intersect(viewport)
	if rect.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	interactions := []layerInteraction{{
		ID:        "conversation:history",
		Rect:      rect,
		Z:         zPaneBackground,
		Click:     ActionReceived{Action: FocusPane, TargetFocus: FocusConversation},
		WheelUp:   ActionReceived{Action: PageUp},
		WheelDown: ActionReceived{Action: PageDown},
	}}

	content := rect
	width := content.Dx()

	if model.HistoryError != nil {
		errRect := image.Rect(content.Min.X, content.Min.Y, content.Max.X, content.Min.Y+1)
		drawLine(scr, errRect.Min.X, errRect.Min.Y, width, model.HistoryError.Message+"  Retry", styles.UV.Error)
		interactions = append(interactions, layerInteraction{
			ID:      "conversation:history-retry",
			Rect:    errRect,
			Z:       zControl,
			Click:   ActionReceived{Action: Retry},
			Primary: ActionReceived{Action: Retry},
		})
		content.Min.Y++
		if content.Empty() {
			return surfaceResult{Rect: rect, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}}
		}
	}

	if len(model.Groups) == 0 {
		var text string
		switch {
		case model.HistoryLoading:
			text = "Loading messages..."
		case model.HistoryDone && model.ActiveChat.IsForum && !model.ActiveTopicKnown && !model.ShowAllTopics:
			text = "Select a topic to view messages"
		case model.HistoryDone:
			text = "No messages"
		default:
			return surfaceResult{Rect: rect, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}}
		}
		displayTextWidth := min(width, displayWidth(text))
		x := content.Min.X + centeredX(width, displayTextWidth)
		y := content.Min.Y + content.Dy()/2
		drawText(scr, x, y, displayTextWidth, text, styles.UV.Muted)
		return surfaceResult{Rect: rect, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}}
	}

	if model.HistoryLoading {
		if content.Dy() <= 0 {
			return surfaceResult{Rect: rect, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}}
		}
		drawText(scr, content.Min.X, content.Min.Y, width, "Loading older messages...", styles.UV.Muted)
		content.Min.Y++
		if content.Empty() {
			return surfaceResult{Rect: rect, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}}
		}
	}

	groups := model.Groups
	if !model.HistoryFollowSelection {
		groups = groupsBeforeSurfaceOffset(model.Groups, model.HistoryOffset)
	}
	inlineThumbnailsByID := make(map[domain.MessageID]thumbnail.Block, len(model.InlineThumbnails))
	for _, thumb := range model.InlineThumbnails {
		inlineThumbnailsByID[thumb.MessageID] = thumb.Block
	}

	selection := messageSelection{ChatID: model.SelectedMessageChat, MessageID: model.SelectedMessage}
	buildGroup := func(group RenderedMessageGroup) messageGroupResult {
		return buildMessageGroupRows(group, width, location, selection, inlineThumbnailsByID)
	}
	results := buildVisibleHistoryResults(groups, content.Dy(), model.HistoryFollowSelection, selection, buildGroup)

	cursor := content.Max.Y
	if model.HistoryFollowSelection {
		cursor = centeredHistoryCursor(results, content)
	}
	var inline []inlinePlacement
	for index := len(results) - 1; index >= 0; index-- {
		if index < len(results)-1 {
			cursor--
		}
		result := results[index]
		top := cursor - result.Height
		fullRect := image.Rect(content.Min.X, top, content.Max.X, cursor)
		visible := fullRect.Intersect(content)
		if !visible.Empty() {
			startRow := visible.Min.Y - fullRect.Min.Y
			endRow := visible.Max.Y - fullRect.Min.Y
			localInteractions, groupInline := drawMessageGroup(scr, visible, result, startRow, endRow, styles, inlineThumbnailsByID)
			for _, li := range localInteractions {
				interactions = append(interactions, layerInteraction{
					ID:    li.ID,
					Rect:  li.Rect.Add(visible.Min),
					Z:     li.Z,
					Click: li.Click,
				})
			}
			for _, placement := range groupInline {
				inline = append(inline, inlinePlacement{
					ImageID: placement.ImageID,
					X:       fullRect.Min.X + placement.X,
					Y:       fullRect.Min.Y + placement.Y,
					Width:   placement.Width,
					Height:  placement.Height,
					Text:    placement.Text,
				})
			}
		}
		cursor = top
		if cursor <= content.Min.Y {
			break
		}
	}

	return surfaceResult{
		Rect:         rect,
		Interactions: interactions,
		Cursor:       renderCursor{X: -1, Y: -1},
		Inline:       clipInlinePlacements(inline, content),
	}
}

// buildVisibleHistoryResults builds only enough groups to cover the viewport.
// Ordinary history is filled backward from its newest remaining group. While
// following keyboard selection, the selected message (possibly inside a tall
// sender group) is surrounded by content for centering and edge clamping.
func buildVisibleHistoryResults(
	groups []RenderedMessageGroup,
	viewportHeight int,
	followSelection bool,
	selection messageSelection,
	build func(RenderedMessageGroup) messageGroupResult,
) []messageGroupResult {
	if len(groups) == 0 || viewportHeight <= 0 {
		return nil
	}
	selected := -1
	if followSelection {
		selected = selectedHistoryGroupIndex(groups, selection)
	}
	if selected < 0 {
		return buildHistoryTailResults(groups, viewportHeight, build)
	}

	center := build(groups[selected])
	selectedStart, selectedEnd := center.SelectedStart, center.SelectedEnd
	remaining := max(0, viewportHeight-(selectedEnd-selectedStart))
	aboveNeed := remaining / 2
	belowNeed := remaining - aboveNeed

	var after []messageGroupResult
	belowExtent := center.Height - selectedEnd
	nextAfter := selected + 1
	for nextAfter < len(groups) && belowExtent < belowNeed {
		result := build(groups[nextAfter])
		after = append(after, result)
		belowExtent += result.Height + 1
		nextAfter++
	}

	// If the selection is near the newest edge, use the unavailable lower
	// half of the viewport for additional older content.
	aboveTarget := aboveNeed
	if nextAfter == len(groups) && belowExtent < belowNeed {
		aboveTarget += belowNeed - belowExtent
	}

	var beforeReverse []messageGroupResult
	aboveExtent := selectedStart
	nextBefore := selected - 1
	for nextBefore >= 0 && aboveExtent < aboveTarget {
		result := build(groups[nextBefore])
		beforeReverse = append(beforeReverse, result)
		aboveExtent += result.Height + 1
		nextBefore--
	}

	// Symmetrically, a selection near the oldest edge gives its unavailable
	// upper half to newer content.
	if nextBefore < 0 && aboveExtent < aboveNeed {
		belowTarget := belowNeed + aboveNeed - aboveExtent
		for nextAfter < len(groups) && belowExtent < belowTarget {
			result := build(groups[nextAfter])
			after = append(after, result)
			belowExtent += result.Height + 1
			nextAfter++
		}
	}

	results := make([]messageGroupResult, 0, len(beforeReverse)+1+len(after))
	for index := len(beforeReverse) - 1; index >= 0; index-- {
		results = append(results, beforeReverse[index])
	}
	results = append(results, center)
	results = append(results, after...)
	return results
}

func buildHistoryTailResults(
	groups []RenderedMessageGroup,
	viewportHeight int,
	build func(RenderedMessageGroup) messageGroupResult,
) []messageGroupResult {
	var reverse []messageGroupResult
	extent := 0
	for index := len(groups) - 1; index >= 0 && extent < viewportHeight; index-- {
		result := build(groups[index])
		if len(reverse) > 0 {
			extent++
		}
		extent += result.Height
		reverse = append(reverse, result)
	}
	results := make([]messageGroupResult, len(reverse))
	for index := range reverse {
		results[len(reverse)-1-index] = reverse[index]
	}
	return results
}

func selectedHistoryGroupIndex(groups []RenderedMessageGroup, selection messageSelection) int {
	for groupIndex, group := range groups {
		for _, message := range group.Messages {
			if message.ChatID == selection.ChatID && message.ID == selection.MessageID {
				return groupIndex
			}
		}
	}
	return -1
}

func centeredHistoryCursor(results []messageGroupResult, content image.Rectangle) int {
	if len(results) == 0 || content.Empty() {
		return content.Max.Y
	}

	totalHeight := 0
	selectedTop := 0
	selectedHeight := 0
	for index, result := range results {
		if index > 0 {
			totalHeight++
		}
		if result.Selected {
			selectedTop = totalHeight + result.SelectedStart
			selectedHeight = result.SelectedEnd - result.SelectedStart
		}
		totalHeight += result.Height
	}
	if selectedHeight == 0 || totalHeight <= content.Dy() {
		return content.Max.Y
	}

	desiredTop := content.Min.Y + (content.Dy()-selectedHeight)/2
	origin := desiredTop - selectedTop
	origin = max(content.Max.Y-totalHeight, min(content.Min.Y, origin))
	return origin + totalHeight
}
