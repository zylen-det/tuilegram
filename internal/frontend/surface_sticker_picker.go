package frontend

import (
	"fmt"
	"image"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/zylen-det/tuilegram/internal/media/thumbnail"
)

func drawStickerPicker(scr uv.Screen, model ViewModel, styles renderStyles) surfaceResult {
	picker := model.StickerPicker
	if picker == nil || model.Width <= 0 || model.Height <= 0 {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	modalW, modalH, columns, rows := StickerGridGeometry(model.Width, model.Height)
	bounds := image.Rect(0, 0, model.Width, model.Height)
	frame := image.Rect((model.Width-modalW)/2, (model.Height-modalH)/2, (model.Width-modalW)/2+modalW, (model.Height-modalH)/2+modalH).Intersect(bounds)
	if frame.Empty() {
		return surfaceResult{Cursor: renderCursor{X: -1, Y: -1}}
	}
	drawModalFrame(scr, frame, styles)

	request := func(action Action) ActionReceived {
		return ActionReceived{Action: action, RequestID: picker.RequestID}
	}
	interactions := []layerInteraction{{
		ID: "sticker-picker:modal", Rect: bounds, Z: zModalFrame - 1, Virtual: true,
		WheelUp: request(StickerMoveUp), WheelDown: request(StickerMoveDown),
	}}
	if title := ansi.Truncate("Stickers", max(0, frame.Dx()-6), ""); title != "" {
		drawText(scr, frame.Min.X+2, frame.Min.Y, frame.Dx()-6, title, styles.UV.Title)
	}
	closeAbs := image.Rect(frame.Max.X-3, frame.Min.Y, frame.Max.X-2, frame.Min.Y+1).Intersect(frame)
	if !closeAbs.Empty() {
		drawText(scr, closeAbs.Min.X, closeAbs.Min.Y, closeAbs.Dx(), "×", styles.UV.Accent)
		interactions = append(interactions, layerInteraction{
			ID:      "sticker-picker:close",
			Rect:    closeAbs,
			Z:       zModalControl,
			Click:   request(Close),
			Primary: request(Close),
		})
	}

	if picker.Loading {
		drawStickerPickerStatus(scr, frame, styles, "Loading stickers…")
		return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}, IsModal: true}
	}
	if picker.Error != nil {
		drawStickerPickerStatus(scr, frame, styles, "Could not load stickers")
		return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}, IsModal: true}
	}
	if len(picker.Catalog) == 0 {
		drawStickerPickerStatus(scr, frame, styles, "No recent or favorite stickers")
		return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}, IsModal: true}
	}

	blocks := make(map[int32]thumbnail.Block, len(model.StickerThumbnails))
	for _, rendered := range model.StickerThumbnails {
		blocks[rendered.StickerFileID] = rendered.Block
	}
	first := max(0, picker.FirstRow) * columns
	last := min(len(picker.Catalog), first+rows*columns)
	var inline []inlinePlacement
	for index := first; index < last; index++ {
		visible := index - first
		row, column := visible/columns, visible%columns
		local := image.Rect(1+column*StickerTileWidth, 2+row*StickerTileHeight,
			1+(column+1)*StickerTileWidth, 2+(row+1)*StickerTileHeight).
			Intersect(image.Rect(1, 1, frame.Dx()-1, frame.Dy()-1))
		if local.Empty() {
			continue
		}
		abs := local.Add(frame.Min)
		sticker := picker.Catalog[index]
		style := styles.UV.Panel
		if index == picker.Selected {
			style = styles.UV.Selected
		}
		drawFilledRect(scr, abs, style)
		id := fmt.Sprintf("sticker:%d", sticker.File.ID)
		click := ActionReceived{Action: StickerActivate, RequestID: picker.RequestID, StickerFileID: sticker.File.ID}
		interactions = append(interactions, layerInteraction{
			ID:        id,
			Rect:      abs,
			Z:         zModalRow,
			Click:     click,
			ListRow:   true,
			WheelUp:   request(StickerMoveUp),
			WheelDown: request(StickerMoveDown),
			Primary:   click,
		})

		block := blocks[sticker.File.ID]
		if block.Width > 0 && block.Height > 0 {
			x := frame.Min.X + local.Min.X + max(0, (local.Dx()-block.Width)/2)
			y := frame.Min.Y + local.Min.Y + max(0, (local.Dy()-block.Height)/2)
			if block.Kitty {
				inline = append(inline, inlinePlacement{ImageID: block.ImageID, X: x, Y: y, Width: block.Width, Height: block.Height, Text: block.Text})
			} else {
				uv.NewStyledString(block.Text).Draw(scr, image.Rect(x, y, x+block.Width, y+block.Height))
			}
			continue
		}
		fallback := sticker.Emoji
		if fallback == "" {
			fallback = "[Sticker]"
		}
		fallback = ansi.Truncate(fallback, local.Dx(), "")
		drawText(scr, frame.Min.X+local.Min.X+max(0, (local.Dx()-displayWidth(fallback))/2), frame.Min.Y+local.Min.Y+local.Dy()/2, local.Dx(), fallback, style)
	}
	return surfaceResult{Rect: frame, Interactions: interactions, Cursor: renderCursor{X: -1, Y: -1}, Inline: inline, IsModal: true}
}

func drawStickerPickerStatus(scr uv.Screen, frame image.Rectangle, styles renderStyles, text string) {
	text = ansi.Truncate(text, max(0, frame.Dx()-4), "")
	if text == "" {
		return
	}
	x := frame.Min.X + max(1, (frame.Dx()-displayWidth(text))/2)
	y := frame.Min.Y + max(2, frame.Dy()/2)
	drawText(scr, x, y, frame.Dx()-4, text, styles.UV.Muted)
}
