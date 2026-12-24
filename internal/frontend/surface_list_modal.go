package frontend

import (
	"fmt"
	"image"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/zylen-det/tuilegram/internal/domain"
	"github.com/zylen-det/tuilegram/internal/frontend/components"
)

// modalRowSpec is one semantic action list row for the shared list modal.
// Header marks a non-actionable structural row (section header, input echo)
// that windowing should keep attached to the rows below it.
type modalRowSpec struct {
	ID       string
	Label    string
	Selected bool
	Action   ActionReceived
	Header   bool
	Key      string // direct activation key for action menus; empty on other lists
}

// rowSelectable is the one actionable-row predicate shared by the manual list
// modal paint and the direct-key shortcut routing: a row participates in the
// interactive hit list (and in keyboard selection) only when it carries an ID
// and a real action and is not a structural header. Section headers and
// informational rows never do, so they stay out of selection while still
// counting in the modal geometry.
func rowSelectable(row modalRowSpec) bool {
	return !row.Header && row.ID != "" && row.Action.Action != NoAction
}

// buildListModal builds the shared action-list modal surface. Geometry is
// owned entirely by components.Modal.Layout; close, rows, and content all
// follow that layout exactly. Actionable rows carry their ID and full-row
// interaction; informational rows are purely visual. Selection is painted
// manually from the authoritative modalRowSpec.Selected flag; list modals
// have no injected editor view.
func drawListModal(scr uv.Screen, bounds image.Rectangle, title string, rows []modalRowSpec, styles renderStyles) surfaceResult {
	return drawListModalWidth(scr, bounds, title, rows, styles, 0)
}

// drawListModalWidth draws the shared list modal onto scr with an optional
// preferred frame width. A nonpositive width preserves the compact shared default.
func drawListModalWidth(scr uv.Screen, bounds image.Rectangle, title string, rows []modalRowSpec, styles renderStyles, width int) surfaceResult {
	if bounds.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	items := make([]components.Item, 0, len(rows))
	selected := -1
	for index, row := range rows {
		items = append(items, components.Item{Label: row.Label})
		if selected < 0 && row.Selected {
			selected = index
		}
	}

	layout := (components.Modal{Title: title, Items: items, Selected: selected, Width: width}).Layout(bounds)
	if layout.Frame.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	frame := layout.Frame

	drawModalFrame(scr, frame, styles)

	var interactions []layerInteraction

	// Title: at (frame.Min.X+2, frame.Min.Y), clipped strictly before the close
	// cell so it never overwrites the top-right border/close corner.
	titleWidth := (layout.Close.X - frame.Min.X) - 2
	if titleWidth > 0 && title != "" {
		clipped := ansi.Truncate(title, titleWidth, "")
		if clipped != "" {
			drawText(scr, frame.Min.X+2, frame.Min.Y, titleWidth, clipped, styles.UV.Title)
		}
	}

	// Close control: exact 1-cell at Close intersect Frame, click Close.
	closeAbs := image.Rect(layout.Close.X, layout.Close.Y, layout.Close.X+1, layout.Close.Y+1).
		Intersect(frame)
	if !closeAbs.Empty() {
		drawText(scr, closeAbs.Min.X, closeAbs.Min.Y, closeAbs.Dx(), "×", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "modal:close",
			Rect:    closeAbs,
			Z:       zModalControl,
			Click:   ActionReceived{Action: Close},
			Primary: ActionReceived{Action: Close},
		})
	}

	// Visible rows, mapped to their spec by row.Index.
	for _, row := range layout.Rows {
		if row.Rect.Empty() {
			continue
		}
		var spec modalRowSpec
		if row.Index >= 0 && row.Index < len(rows) {
			spec = rows[row.Index]
		}

		rowStyle := styles.UV.Panel
		if spec.Selected {
			rowStyle = styles.UV.Selected
		}
		drawFilledRect(scr, row.Rect, rowStyle)

		if rowSelectable(spec) {
			interactions = append(interactions, layerInteraction{
				ID:      spec.ID,
				Rect:    row.Rect,
				Z:       zModalRow,
				Click:   spec.Action,
				ListRow: true,
				Primary: spec.Action,
			})
		}
		drawModalRowLabel(scr, row, spec, rowStyle)
	}

	// The shortcut column is shared chrome on top of the manual row paint.
	for _, row := range layout.Rows {
		if row.Index < 0 || row.Index >= len(rows) || rows[row.Index].Key == "" || row.Rect.Dx() < 3 {
			continue
		}
		keyStyle := styles.UV.Muted
		if rows[row.Index].Selected {
			keyStyle.Bg = styles.UV.Selected.Bg
		}
		drawLine(scr, row.Rect.Max.X-1, row.Rect.Min.Y, 1, rows[row.Index].Key, keyStyle)
	}

	return surfaceResult{
		Rect:         frame,
		Interactions: interactions,
		Cursor:       renderCursor{X: -1, Y: -1},
		IsModal:      true,
	}
}

// Both the renderer and the direct-key shortcut routing use this width so the
// reference action fits on one line in normal-sized terminals.
const messageActionModalWidth = 48

// drawActionModal adapts the message action menu into the shared list modal.
// Selection follows the generated capability-gated row order rather than
// capability ordinals. View image, Reply, reference navigation, and Copy
// survive loading/error states; every other actionable row is gated on a
// settled menu.
func drawActionModal(scr uv.Screen, model ViewModel, styles renderStyles) surfaceResult {
	if model.MessageMenu == nil {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	menu := model.MessageMenu
	if menu.LinkAction != NoAction {
		title := "Copy link"
		if menu.LinkAction == OpenMessageLink {
			title = "Open link"
		}
		rows := messageLinkRows(menu)
		// Keep the selected link visible when the list exceeds the terminal.
		visible := max(1, model.Height-5)
		if len(rows) > visible {
			start := max(0, menu.LinkSelected-visible+1)
			rows = rows[start:min(len(rows), start+visible)]
		}
		return drawListModalWidth(scr, image.Rect(0, 0, model.Width, model.Height), title, rows, styles, messageActionModalWidth)
	}
	return drawListModalWidth(scr, image.Rect(0, 0, model.Width, model.Height), "Message actions", messageActionRows(menu), styles, messageActionModalWidth)
}

func messageLinkRows(menu *MessageActionMenu) []modalRowSpec {
	if menu == nil || menu.LinkAction == NoAction {
		return nil
	}
	rows := make([]modalRowSpec, 0, len(menu.Links))
	for index, link := range menu.Links {
		rows = append(rows, modalRowSpec{
			ID: fmt.Sprintf("message-link:%d", index), Label: link.Label,
			Selected: index == menu.LinkSelected,
			Action:   ActionReceived{Action: SelectMessageLink, ChatID: menu.ChatID, MessageID: menu.MessageID, CommandIndex: index},
		})
	}
	return rows
}

// messageActionRows is the single displayed row source for the message action
// menu: every actionable row in generated order plus the trailing
// loading/error informational row. Nothing else may compile this list; the
// renderer and the keyboard shortcut routing both call it so row order,
// gating, labels, semantic payloads, and the selected row stay identical.
func messageActionRows(menu *MessageActionMenu) []modalRowSpec {
	if menu == nil {
		return nil
	}
	rows := make([]modalRowSpec, 0, 12)

	if (menu.MediaFile.Downloaded && menu.MediaFile.LocalPath != "") || (menu.MediaFile.ID != 0 && menu.MediaFile.CanDownload) {
		id := "action:view-image"
		label := "View image"
		switch menu.MediaKind {
		case domain.MessageVideo:
			id = "action:open-video"
			label = "Open video"
		case domain.MessageAudio:
			id = "action:open-audio"
			label = "Open audio"
		case domain.MessageDocument:
			id = "action:open-file"
			label = "Open file"
		case domain.MessageAnimation:
			id = "action:open-animation"
			label = "Open animation"
		case domain.MessageVoiceNote:
			id = "action:open-voice-note"
			label = "Open voice note"
		case domain.MessageVideoNote:
			id = "action:open-video-note"
			label = "Open video note"
		}
		rows = append(rows, modalRowSpec{
			ID:     id,
			Label:  label,
			Action: ActionReceived{Action: ViewMessageMedia, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}

	if menu.Capabilities.Reply {
		rows = append(rows, modalRowSpec{
			ID:     "action:reply",
			Label:  "Reply",
			Action: ActionReceived{Action: ReplyMessage, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if menu.ReferencedMessageID > 0 {
		rows = append(rows, modalRowSpec{
			ID:     "action:go-to-reference",
			Label:  "Go to referenced message",
			Action: ActionReceived{Action: GoToReferencedMessage, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if !menu.Loading && menu.Error == nil && menu.Capabilities.Forward {
		rows = append(rows, modalRowSpec{
			ID:     "action:forward",
			Label:  "Forward",
			Action: ActionReceived{Action: ForwardMessageSource, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if !menu.Loading && menu.Error == nil && menu.Capabilities.Edit {
		rows = append(rows, modalRowSpec{
			ID:     "action:edit",
			Label:  "Edit",
			Action: ActionReceived{Action: EditMessage, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if menu.Capabilities.Copy {
		rows = append(rows, modalRowSpec{
			ID:     "action:copy",
			Label:  "Copy",
			Action: ActionReceived{Action: CopyMessage, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if len(menu.Links) > 0 {
		rows = append(rows,
			modalRowSpec{ID: "action:copy-link", Label: "Copy link", Action: ActionReceived{Action: CopyMessageLink, ChatID: menu.ChatID, MessageID: menu.MessageID}},
			modalRowSpec{ID: "action:open-link", Label: "Open link", Action: ActionReceived{Action: OpenMessageLink, ChatID: menu.ChatID, MessageID: menu.MessageID}},
		)
	}
	if menu.UserID != 0 {
		rows = append(rows, modalRowSpec{
			ID:     "action:user-info",
			Label:  "User info",
			Action: ActionReceived{Action: ViewUserInfo, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if !menu.Loading && menu.Error == nil && menu.CanReact {
		rows = append(rows, modalRowSpec{
			ID:     "action:react",
			Label:  "React",
			Action: ActionReceived{Action: ReactMessage, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if !menu.Loading && menu.Error == nil && menu.Capabilities.Pin {
		pinLabel := "Pin"
		if menu.Pinned {
			pinLabel = "Unpin"
		}
		rows = append(rows, modalRowSpec{
			ID:     "action:pin",
			Label:  pinLabel,
			Action: ActionReceived{Action: PinMessage, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if !menu.Loading && menu.Error == nil && menu.Capabilities.DeleteForSelf {
		rows = append(rows, modalRowSpec{
			ID:     "action:delete",
			Label:  "Delete",
			Action: ActionReceived{Action: DeleteMessage, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if !menu.Loading && menu.Error == nil && menu.Capabilities.DeleteForAll {
		rows = append(rows, modalRowSpec{
			ID:     "action:delete-all",
			Label:  "Delete for everyone",
			Action: ActionReceived{Action: DeleteForEveryone, ChatID: menu.ChatID, MessageID: menu.MessageID},
		})
	}
	if menu.Loading {
		rows = append(rows, modalRowSpec{Label: "Loading actions..."})
	} else if menu.Error != nil {
		rows = append(rows, modalRowSpec{Label: "Actions unavailable"})
	}
	if menu.JumpRequestID != 0 {
		rows = append(rows, modalRowSpec{Label: "Opening referenced message..."})
	}

	for index := range rows {
		rows[index].Selected = index == menu.Selected
		rows[index].Key = actionModalShortcut(rows[index].Action.Action)
	}
	return rows
}

// drawReactionPicker adapts the reaction picker into the shared list modal.
func drawReactionPicker(scr uv.Screen, model ViewModel, styles renderStyles) surfaceResult {
	if model.ReactionPicker == nil {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	return drawListModal(scr, image.Rect(0, 0, model.Width, model.Height), "React", reactionRows(model.ReactionPicker), styles)
}

// reactionRows is the single displayed row source for the reaction picker: one
// row per ReactionPalette entry in exact order. The Rune encodes the
// palette index as a supplementary-plane code point, preserving the
// mouse/reducer contract.
func reactionRows(picker *ReactionPicker) []modalRowSpec {
	if picker == nil {
		return nil
	}
	rows := make([]modalRowSpec, 0, len(ReactionPalette))
	for index, emoji := range ReactionPalette {
		rows = append(rows, modalRowSpec{
			ID:       fmt.Sprintf("reaction:%d", index),
			Label:    emoji,
			Selected: index == picker.Selected,
			Action: ActionReceived{
				Action:    Activate,
				ChatID:    picker.ChatID,
				MessageID: picker.MessageID,
				Rune:      rune(index + 0x10000),
			},
		})
	}
	return rows
}

// drawForwardPicker adapts the forward picker into the shared list modal.
func drawForwardPicker(scr uv.Screen, model ViewModel, styles renderStyles) surfaceResult {
	if model.ForwardPicker == nil {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	return drawListModal(scr, image.Rect(0, 0, model.Width, model.Height), "Forward to", forwardRows(model.ForwardPicker, model.Chats), styles)
}

// forwardRows is the single displayed row source for the forward picker: one
// row per ChatRow entry in exact current order. The destination is the
// chat's own ID, so the semantic payload survives chat reordering.
func forwardRows(picker *ForwardPicker, chats []ChatRow) []modalRowSpec {
	if picker == nil {
		return nil
	}
	rows := make([]modalRowSpec, 0, len(chats))
	for index, row := range chats {
		rows = append(rows, modalRowSpec{
			ID:       fmt.Sprintf("forward:%d:%d", index, row.Chat.ID),
			Label:    row.Chat.Title,
			Selected: index == picker.SelectedChat,
			Action:   ActionReceived{Action: Activate, ChatID: row.Chat.ID},
		})
	}
	return rows
}

// drawModalRowLabel paints an intrinsic label at row.Rect.Min + (1,0) when
// there is room, clipped to the row width minus the leading cell.
func drawModalRowLabel(scr uv.Screen, row components.Row, spec modalRowSpec, rowStyle uv.Style) {
	labelWidth := row.Rect.Dx() - 1
	if spec.Key != "" {
		labelWidth -= 2 // gap plus right-aligned key
	}
	if labelWidth <= 0 || spec.Label == "" {
		return
	}
	clipped := ansi.Truncate(spec.Label, labelWidth, "")
	if clipped == "" {
		return
	}
	if strings.ContainsRune(clipped, '\x1b') {
		labelRect := image.Rect(row.Rect.Min.X+1, row.Rect.Min.Y, row.Rect.Min.X+1+labelWidth, row.Rect.Min.Y+1)
		uv.NewStyledString(clipped).Draw(scr, labelRect)
		return
	}
	drawText(scr, row.Rect.Min.X+1, row.Rect.Min.Y, labelWidth, clipped, rowStyle)
}
