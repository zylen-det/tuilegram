package frontend

import (
	"image"
	"strings"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// authorizationData is the content model for the shared authorization
// surface. It serves both the standalone authorization shell and the in-app
// Prompt/FocusAuth flow.
type authorizationData struct {
	Label     string
	Guidance  string
	Input     string
	Secret    bool
	Submitted bool
	Status    string
	Waiting   bool
}

// authorizationBoundsUsable reports whether the fixed authorization geometry
// has room for its nine rows and at least one inner content cell. Smaller
// viewports belong to composeTooSmall rather than this shared builder.
func authorizationBoundsUsable(bounds image.Rectangle) bool {
	return bounds.Dx() >= 9 && bounds.Dy() >= 9
}

// authorizationInputRect derives the absolute input field rect from the
// shared authorization frame geometry: a centered frame of width
// min(56, bounds.Dx()-4) and height min(9, bounds.Dy()), with the input row
// two cells inside the left border, one row below the title (frameY+4),
// frameWidth-4 cells wide and exactly one row tall. Unusable bounds return
// an empty rect.
func authorizationInputRect(bounds image.Rectangle) image.Rectangle {
	if !authorizationBoundsUsable(bounds) {
		return image.Rectangle{}
	}
	frameWidth := min(56, bounds.Dx()-4)
	frameHeight := min(9, bounds.Dy())
	frameX := bounds.Min.X + (bounds.Dx()-frameWidth)/2
	frameY := bounds.Min.Y + (bounds.Dy()-frameHeight)/2
	inputX := frameX + 2
	inputY := frameY + 4
	return image.Rect(inputX, inputY, inputX+frameWidth-4, inputY+1)
}

// drawAuthorization draws the authorization surface directly onto scr within a
// centered rounded frame. It returns the surface rect plus the absolute cursor
// when visible. The surface has no interactions.
func drawAuthorization(scr uv.Screen, bounds image.Rectangle, data authorizationData, styles renderStyles, authorizationView ...string) surfaceResult {
	if !authorizationBoundsUsable(bounds) {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	frameWidth := min(56, bounds.Dx()-4)
	frameHeight := min(9, bounds.Dy())
	frameX := bounds.Min.X + (bounds.Dx()-frameWidth)/2
	frameY := bounds.Min.Y + (bounds.Dy()-frameHeight)/2
	frame := image.Rect(frameX, frameY, frameX+frameWidth, frameY+frameHeight)

	drawModalFrame(scr, frame, styles)

	innerWidth := frameWidth - 4
	inputRect := authorizationInputRect(bounds)

	// Title sits on the top border row. Clip without padding so it does not
	// overwrite the remaining horizontal border.
	if innerWidth > 0 {
		drawText(scr, frameX+2, frameY, innerWidth, "Authorization", styles.UV.Title)
	}

	cursor := renderCursor{X: -1, Y: -1}

	if data.Status != "" {
		// Submitted prompts remain visible as a non-interactive progress state
		// until Telegram requests the next value or completes authorization.
		drawText(scr, frameX+2, frameY+1, innerWidth, data.Label, styles.UV.Emphasis)
		drawText(scr, frameX+2, frameY+3, innerWidth, data.Status, styles.UV.Accent)
		drawText(scr, frameX+2, frameY+5, innerWidth, "Please wait for Telegram", styles.UV.Muted)
	} else if data.Waiting {
		// Waiting state: no input field or cursor.
		drawText(scr, frameX+2, frameY+2, innerWidth, "Connecting to Telegram", styles.UV.Emphasis)
		drawText(scr, frameX+2, frameY+4, innerWidth, "Waiting for authorization", styles.UV.Muted)
	} else if len(authorizationView) > 0 {
		// Production cut-over: embed the injected Huh Input View in the shared
		// input rect. The legacy Prompt.Input display, placeholder and terminal
		// cursor are suppressed; an empty injected view stays empty and never
		// falls back to data.Input.
		drawText(scr, frameX+2, frameY+1, innerWidth, data.Label, styles.UV.Emphasis)
		drawText(scr, frameX+2, frameY+2, innerWidth, data.Guidance, styles.UV.Muted)

		clipped := clipAuthorizationInputView(authorizationView[0], inputRect.Dx())
		if clipped != "" && !inputRect.Empty() {
			uv.NewStyledString(clipped).Draw(scr, inputRect)
		}

		drawText(scr, frameX+2, frameY+5, innerWidth, "Enter: continue   Backspace: delete   Ctrl-C: quit", styles.UV.Muted)
		if data.Submitted {
			drawText(scr, frameX+2, frameY+6, innerWidth, "Input accepted; waiting for authorization", styles.UV.Accent)
		}
	} else {
		drawText(scr, frameX+2, frameY+1, innerWidth, data.Label, styles.UV.Emphasis)
		drawText(scr, frameX+2, frameY+2, innerWidth, data.Guidance, styles.UV.Muted)

		displayed, cursorOffset := authorizationDisplay(data, innerWidth)
		// The input field leaves foreground unset so its text inherits
		// tea.View.ForegroundColor while remaining inside inputRect.
		drawText(scr, inputRect.Min.X, inputRect.Min.Y, inputRect.Dx(), displayed, uv.Style{})

		drawText(scr, frameX+2, frameY+5, innerWidth, "Enter: continue   Backspace: delete   Ctrl-C: quit", styles.UV.Muted)
		if data.Submitted {
			drawText(scr, frameX+2, frameY+6, innerWidth, "Input accepted; waiting for authorization", styles.UV.Accent)
		}

		// Visible cursor at the absolute end of the displayed input, clamped
		// before the inner right edge.
		cursorX := min(inputRect.Min.X+cursorOffset, inputRect.Max.X-1)
		cursor = renderCursor{X: cursorX, Y: inputRect.Min.Y, Visible: true}
	}

	return surfaceResult{
		Rect:    frame,
		Cursor:  cursor,
		IsModal: true,
	}
}

// clipAuthorizationInputView restricts an injected Huh authorization View to
// exactly the one-row input rect: the first line only, ANSI-truncated to
// `width` cells so ANSI sequences and wide runes keep their cell width.
// Returns empty string when the view is empty or the width is invalid.
func clipAuthorizationInputView(view string, width int) string {
	if view == "" || width <= 0 {
		return ""
	}
	return ansi.Truncate(strings.Split(view, "\n")[0], width, "")
}

// authorizationDisplay computes the input field display text and the cursor
// offset (in cells) within the input. Empty input shows the placeholder but
// keeps the cursor at offset 0. Secret input masks each rune with a bullet.
func authorizationDisplay(data authorizationData, innerWidth int) (displayed string, cursorOffset int) {
	if data.Secret {
		masked := strings.Repeat("•", utf8.RuneCountInString(data.Input))
		displayed = trailingCells(masked, innerWidth-1)
		cursorOffset = displayWidth(displayed)
		return displayed, cursorOffset
	}
	if data.Input == "" {
		return "Type here…", 0
	}
	displayed = trailingCells(data.Input, innerWidth-1)
	return displayed, displayWidth(displayed)
}

// composeAuthorization is the standalone-auth frame path. It draws the
// authorization surface directly onto a fresh screen buffer and returns no
// hits/overlay.
func composeAuthorization(bounds image.Rectangle, data authorizationData) frameResult {
	if !authorizationBoundsUsable(bounds) {
		return frameResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	styles := newRenderStyles(false)
	scr := uv.NewScreenBuffer(bounds.Dx(), bounds.Dy())
	surface := drawAuthorization(scr, bounds, data, styles)

	return frameResult{
		Content: uv.TrimSpace(scr.Render()),
		Hits:    nil,
		Cursor:  surface.Cursor,
		Overlay: overlayRequest{},
	}
}

// composeTooSmall renders a full-size screen with a centered warning line for
// viewports below the minimum. It returns no hits/cursor/overlay. Zero or
// negative bounds return an empty frame safely.
func composeTooSmall(bounds image.Rectangle, message string) frameResult {
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return frameResult{Cursor: renderCursor{X: -1, Y: -1}}
	}

	styles := newRenderStyles(false)
	scr := uv.NewScreenBuffer(bounds.Dx(), bounds.Dy())
	lineWidth := min(bounds.Dx(), displayWidth(message))
	x := centeredX(bounds.Dx(), lineWidth)
	y := bounds.Dy() / 2
	drawText(scr, x, y, lineWidth, message, styles.UV.Warning)

	return frameResult{
		Content: uv.TrimSpace(scr.Render()),
		Hits:    nil,
		Cursor:  renderCursor{X: -1, Y: -1},
		Overlay: overlayRequest{},
	}
}
