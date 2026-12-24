package frontend

import (
	"image"

	uv "github.com/charmbracelet/ultraviolet"
)

// drawDetails draws the details pane directly onto scr and returns its
// absolute viewport interactions.
func drawDetails(scr uv.Screen, model ViewModel, styles renderStyles) []layerInteraction {
	rect := model.Layout.Details.Intersect(image.Rect(0, 0, model.Width, model.Height))
	if rect.Empty() {
		return nil
	}

	interactions, ok := drawPane(scr, rect, "Info", model.Focus == FocusDetails, "pane:details", FocusDetails, styles)
	if !ok {
		return nil
	}

	// Close control in the top-right corner when width permits.
	if rect.Dx() >= 2 {
		closeRect := image.Rect(rect.Max.X-2, rect.Min.Y, rect.Max.X-1, rect.Min.Y+1)
		drawText(scr, closeRect.Min.X, closeRect.Min.Y, 1, "×", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "details:close",
			Rect:    closeRect,
			Z:       zControl,
			Click:   ActionReceived{Action: ToggleDetails},
			Primary: ActionReceived{Action: ToggleDetails},
		})
	}

	inner := rect.Inset(1)
	if inner.Empty() {
		return interactions
	}

	detailsChat := model.DetailsChat
	if detailsChat.ID == 0 {
		detailsChat = model.ActiveChat
	}
	if detailsChat.ID == 0 {
		text := "No conversation"
		width := min(inner.Dx(), displayWidth(text))
		x := inner.Min.X + centeredX(inner.Dx(), width)
		y := inner.Min.Y + inner.Dy()/2
		drawText(scr, x, y, width, text, styles.UV.Muted)
		return interactions
	}

	row := detailsChatSurfaceRow(model)

	avatarWidth := min(12, inner.Dx())
	avatarHeight := min(6, inner.Dy())
	avatarX := inner.Min.X + (inner.Dx()-avatarWidth)/2
	avatarRect := image.Rect(avatarX, inner.Min.Y, avatarX+avatarWidth, inner.Min.Y+avatarHeight)
	y := avatarRect.Max.Y + 1

	if drawAvatar(scr, avatarRect, row.Avatar, row.AvatarKey, detailsChat.Title, styles) &&
		row.AvatarError != nil && avatarRect.Dx() == 12 && avatarRect.Dy() == 6 {
		drawText(scr, avatarRect.Min.X, avatarRect.Max.Y-1, avatarRect.Dx(), "Retry", styles.UV.Error)
		interactions = append(interactions, layerInteraction{
			ID:    "details:avatar-retry",
			Rect:  avatarRect,
			Z:     zControl,
			Click: ActionReceived{Action: Retry, AvatarKey: row.AvatarKey},
		})
	}

	// Centered title.
	if y < inner.Max.Y {
		titleWidth := min(inner.Dx(), displayWidth(detailsChat.Title))
		titleX := inner.Min.X + centeredX(inner.Dx(), titleWidth)
		drawText(scr, titleX, y, titleWidth, detailsChat.Title, styles.UV.Emphasis)
		y++
	}

	// Optional @username.
	if detailsChat.Username != "" && y < inner.Max.Y {
		userText := "@" + detailsChat.Username
		userWidth := min(inner.Dx(), displayWidth(userText))
		userX := inner.Min.X + centeredX(inner.Dx(), userWidth)
		drawText(scr, userX, y, userWidth, userText, styles.UV.Muted)
		y++
	}

	selected := model.DetailsSelected
	focused := model.Focus == FocusDetails
	for index, item := range DetailsActionItems(detailsChat) {
		if y >= inner.Max.Y {
			break
		}
		text := item.Label
		if focused && selected == index {
			text = "> " + text
		}
		width := min(inner.Dx(), displayWidth(text))
		x := inner.Min.X + (inner.Dx()-width)/2
		actionRect := image.Rect(x, y, x+width, y+1)
		drawText(scr, x, y, width, text, styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      detailsActionID(item.Action),
			Rect:    actionRect,
			Z:       zControl,
			Click:   ActionReceived{Action: item.Action},
			ListRow: true,
			Primary: ActionReceived{Action: item.Action},
		})
		y++
	}

	return interactions
}

func detailsActionID(action Action) string {
	switch action {
	case OpenDetailsAvatar:
		return "details:view-image"
	case OpenMembers:
		return "details:members"
	case OpenInviteLinks:
		return "details:invite-links"
	case OpenGroupPermissions:
		return "details:group-permissions"
	case OpenChatSettings:
		return "details:chat-settings"
	default:
		return "details:action"
	}
}
