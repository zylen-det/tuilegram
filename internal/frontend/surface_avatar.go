package frontend

import (
	"hash/fnv"
	"image"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/zylen-det/tuilegram/internal/media/pixel"
)

// drawAvatar draws an avatar directly onto scr within rect.
func drawAvatar(scr uv.Screen, rect image.Rectangle, avatar pixel.Avatar, seed, name string, styles renderStyles) bool {
	if rect.Empty() {
		return false
	}

	if avatar.Width > 0 && avatar.Height > 0 && avatar.Width <= len(avatar.Cells)/avatar.Height {
		drawRealAvatar(scr, rect, avatar, styles)
		return true
	}
	drawPlaceholderAvatar(scr, rect, seed, name, styles)
	return true
}

func drawRealAvatar(scr uv.Screen, rect image.Rectangle, avatar pixel.Avatar, styles renderStyles) {
	var faint uint8
	if styles.Dim {
		faint = uv.AttrFaint
	}
	w, h := rect.Dx(), rect.Dy()
	for localY := 0; localY < h; localY++ {
		sourceY := localY * avatar.Height / h
		for localX := 0; localX < w; localX++ {
			sourceX := localX * avatar.Width / w
			cell := avatar.Cells[sourceY*avatar.Width+sourceX]
			c := uv.Cell{
				Content: "▀",
				Width:   1,
				Style: uv.Style{
					Fg:    rgba(rgb{cell.Foreground.R, cell.Foreground.G, cell.Foreground.B}),
					Bg:    rgba(rgb{cell.Background.R, cell.Background.G, cell.Background.B}),
					Attrs: faint,
				},
			}
			scr.SetCell(rect.Min.X+localX, rect.Min.Y+localY, &c)
		}
	}
}

var avatarPlaceholderPalette = [][2]rgb{
	{{42, 122, 142}, {22, 63, 75}},
	{{159, 83, 103}, {76, 38, 49}},
	{{87, 137, 79}, {39, 66, 36}},
	{{154, 113, 54}, {72, 51, 23}},
}

type avatarPlaceholderUVStyles struct {
	fill    uv.Style
	initial uv.Style
}

var cachedAvatarPlaceholderUVStyles = func() [2][4]avatarPlaceholderUVStyles {
	var out [2][4]avatarPlaceholderUVStyles
	for dimIdx, dim := range []bool{false, true} {
		var faint uint8
		if dim {
			faint = uv.AttrFaint
		}
		for i, colors := range avatarPlaceholderPalette {
			out[dimIdx][i] = avatarPlaceholderUVStyles{
				fill: uv.Style{
					Fg:    rgba(colors[0]),
					Bg:    rgba(colors[1]),
					Attrs: faint,
				},
				initial: uv.Style{
					Fg:    rgba(textColor),
					Bg:    rgba(colors[1]),
					Attrs: uv.AttrBold | faint,
				},
			}
		}
	}
	return out
}()

func drawPlaceholderAvatar(scr uv.Screen, rect image.Rectangle, seed, name string, styles renderStyles) {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(seed))
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write([]byte(name))
	paletteIdx := int(hash.Sum32()) % len(avatarPlaceholderPalette)

	dimIdx := 0
	if styles.Dim {
		dimIdx = 1
	}
	pal := cachedAvatarPlaceholderUVStyles[dimIdx][paletteIdx]

	w, h := rect.Dx(), rect.Dy()
	fillCell := uv.Cell{Content: "░", Width: 1, Style: pal.fill}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			c := fillCell
			scr.SetCell(x, y, &c)
		}
	}

	initials := avatarSurfaceInitials(name)
	clipped := ansi.Truncate(initials, w, "")
	if clipped != "" {
		clippedW := displayWidth(clipped)
		initialX := centeredX(w, clippedW)
		initialY := h / 2
		drawText(scr, rect.Min.X+initialX, rect.Min.Y+initialY, clippedW, clipped, pal.initial)
	}
}
