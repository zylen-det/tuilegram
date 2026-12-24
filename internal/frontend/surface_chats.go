package frontend

import (
	"fmt"
	"image"
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// drawChats draws the chats pane directly onto scr and returns its absolute
// viewport interactions.
func drawChats(scr uv.Screen, model ViewModel, location *time.Location, styles renderStyles) []layerInteraction {
	rect := model.Layout.Chats.Intersect(image.Rect(0, 0, model.Width, model.Height))
	if rect.Empty() {
		return nil
	}

	interactions, ok := drawPane(scr, rect, "Chats", model.Focus == FocusChats, "pane:chats", FocusChats, styles)
	if !ok {
		return nil
	}

	inner := rect.Inset(1)
	if inner.Empty() {
		return interactions
	}

	rowsTop := inner.Min.Y
	switch {
	case model.ChatsError != nil:
		drawLine(scr, inner.Min.X, rowsTop, inner.Dx(), model.ChatsError.Message, styles.UV.Error)
		if len(model.Chats) == 0 {
			return interactions
		}
		rowsTop++
	case model.ChatsLoading:
		drawLine(scr, inner.Min.X, rowsTop, inner.Dx(), "Loading chats...", styles.UV.Muted)
		if len(model.Chats) == 0 {
			return interactions
		}
		rowsTop++
	case model.ChatsLoaded && len(model.Chats) == 0:
		drawLine(scr, inner.Min.X, rowsTop, inner.Dx(), "No chats", styles.UV.Muted)
		return interactions
	}

	capacity := max(0, (inner.Max.Y-rowsTop)/chatRowHeight)
	if capacity == 0 {
		return interactions
	}

	focused := -1
	selected := -1
	for index, row := range model.Chats {
		if row.Focused && focused < 0 {
			focused = index
		}
		if row.Selected && selected < 0 {
			selected = index
		}
	}
	visible := focused
	if visible < 0 {
		visible = selected
	}
	start := 0
	if visible >= capacity {
		start = visible - capacity + 1
	}

	end := min(len(model.Chats), start+capacity)
	for index := start; index < end; index++ {
		row := model.Chats[index]
		y := rowsTop + (index-start)*chatRowHeight
		rowRect := image.Rect(inner.Min.X, y, inner.Max.X, min(inner.Max.Y, y+chatRowHeight))
		rowInteractions := drawChatRow(scr, row, rowRect, location, styles)
		interactions = append(interactions, rowInteractions...)
	}

	return interactions
}

func drawChatRow(scr uv.Screen, row ChatRow, rect image.Rectangle, location *time.Location, styles renderStyles) []layerInteraction {
	if rect.Empty() {
		return nil
	}

	if row.Focused {
		drawFilledRect(scr, rect, styles.UV.Selected)
	}

	interactions := []layerInteraction{{
		ID:        fmt.Sprintf("chat:%d", row.Chat.ID),
		Rect:      rect,
		Z:         zRowBackground,
		Click:     ActionReceived{Action: FocusChat, ChatID: row.Chat.ID},
		ListRow:   true,
		WheelUp:   ActionReceived{Action: SelectPrevious},
		WheelDown: ActionReceived{Action: SelectNext},
	}}

	avatarRect := image.Rect(rect.Min.X, rect.Min.Y, min(rect.Max.X, rect.Min.X+6), min(rect.Max.Y, rect.Min.Y+3))
	textX := min(rect.Dx(), avatarRect.Dx()+1)

	if drawAvatar(scr, avatarRect, row.Avatar, row.AvatarKey, row.Chat.Title, styles) && row.AvatarError != nil {
		drawText(scr, avatarRect.Min.X, avatarRect.Max.Y-1, avatarRect.Dx(), "Retry", styles.UV.Error)
		interactions = append(interactions, layerInteraction{
			ID:    fmt.Sprintf("chat-avatar-retry:%d", row.Chat.ID),
			Rect:  avatarRect,
			Z:     zControl,
			Click: ActionReceived{Action: Retry, AvatarKey: row.AvatarKey},
		})
	}

	preview := row.Chat.LastMessage
	timestamp := row.Chat.LastMessageAt
	hasDraft := row.Draft.Text != "" || row.Draft.ReplyToMessageID > 0
	if hasDraft {
		draftText := strings.Join(strings.Fields(row.Draft.Text), " ")
		if draftText == "" {
			draftText = "Replying to message"
		}
		preview = "Draft: " + draftText
		if row.Draft.Date > 0 {
			timestamp = row.Draft.Date
		}
	}

	titleStyle := styles.UV.Emphasis
	if row.Selected {
		titleStyle = styles.UV.Accent
	}
	previewStyle := styles.UV.Panel
	if hasDraft {
		previewStyle = styles.UV.Emphasis
	}
	metadataStyle := styles.UV.Muted
	if row.Focused {
		selBg := rgba(selectedColor)
		titleStyle.Bg = selBg
		previewStyle.Bg = selBg
		metadataStyle.Bg = selBg
	}

	width := rect.Dx() - textX
	if width > 0 && rect.Dy() >= 1 {
		drawText(scr, rect.Min.X+textX, rect.Min.Y, width, row.Chat.Title, titleStyle)
		if rect.Dy() >= 2 {
			drawText(scr, rect.Min.X+textX, rect.Min.Y+1, width, preview, previewStyle)
		}
		if rect.Dy() >= 3 {
			meta := chatMetadataSurface(timestamp, row.Chat.UnreadCount, row.Chat.UnreadMentionCount, row.Chat.Muted, location)
			drawText(scr, rect.Min.X+textX, rect.Min.Y+2, width, meta, metadataStyle)
		}
	}

	return interactions
}
