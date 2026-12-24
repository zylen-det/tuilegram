package frontend

import (
	"image"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/zylen-det/tuilegram/internal/domain"
)

// drawStatus draws the status bar directly onto scr.
func drawStatus(scr uv.Screen, model ViewModel, styles renderStyles) {
	rect := model.Layout.Status.Intersect(image.Rect(0, 0, model.Width, model.Height))
	if rect.Empty() {
		return
	}

	connection := connectionText(model.Connection)
	connectionX := rect.Max.X - displayWidth(connection) - 1
	connectionVisible := connectionX > rect.Min.X

	// Brand.
	brandRight := rect.Max.X
	if connectionVisible {
		brandRight = connectionX
	}
	brandWidth := max(0, brandRight-(rect.Min.X+1))
	drawText(scr, rect.Min.X+1, rect.Min.Y, brandWidth, "tuilegram", styles.UV.Accent)

	// Connection text.
	if connectionVisible {
		connStyle := styles.UV.Muted
		switch model.Connection {
		case domain.ConnectionOnline:
			connStyle.Fg = rgba(accentColor)
		case domain.ConnectionOffline:
			connStyle.Fg = rgba(offlineColor)
		case domain.ConnectionReconnecting:
			connStyle.Fg = rgba(warningColor)
		}
		drawText(scr, connectionX, rect.Min.Y, rect.Max.X-connectionX, connection, connStyle)
	}

	// Title.
	title := model.ActiveChat.Title
	if title == "" {
		title = "Chats"
	}
	cx := rect.Min.X + centeredX(rect.Dx(), displayWidth(title))
	left := rect.Min.X + displayWidth("tuilegram") + 3
	right := connectionX - 2
	titleX := cx
	if titleX < left {
		titleX = left
	}
	if titleX < right {
		drawText(scr, titleX, rect.Min.Y, right-titleX, title, styles.UV.Base)
	}
}
