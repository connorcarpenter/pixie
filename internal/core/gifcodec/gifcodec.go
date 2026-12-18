// Package gifcodec encodes frames and sprites as GIFs, and reads and writes
// GIF comment blocks.
package gifcodec

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"

	"github.com/connorcarpenter/pixie/internal/core/frame"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
)

// paletteOf collects the colours of imgs in first-seen order, black first.
// Transparent pixels are black.
type paletteOf struct {
	pal   color.Palette
	index map[uint32]uint8
}

func newPalette() *paletteOf {
	p := &paletteOf{index: map[uint32]uint8{}}
	p.add(sprite.RGB(0, 0, 0))
	return p
}

func (p *paletteOf) add(c sprite.Color) (uint8, error) {
	k := c.RGB24()
	if i, ok := p.index[k]; ok {
		return i, nil
	}
	if len(p.pal) == 256 {
		return 0, errors.New("gifcodec: more than 256 colours")
	}
	i := uint8(len(p.pal))
	p.pal = append(p.pal, color.RGBA{uint8(k >> 16), uint8(k >> 8), uint8(k), 255})
	p.index[k] = i
	return i, nil
}

// paletted converts w×h pixels given by at into a paletted image.
func (p *paletteOf) paletted(w, h int, at func(x, y int) sprite.Color) (*image.Paletted, error) {
	img := image.NewPaletted(image.Rect(0, 0, w, h), nil)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i, err := p.add(at(x, y))
			if err != nil {
				return nil, err
			}
			img.SetColorIndex(x, y, i)
		}
	}
	return img, nil
}

func encode(g *gif.GIF, pal color.Palette) ([]byte, error) {
	for _, img := range g.Image {
		img.Palette = pal
	}
	g.Config.ColorModel = pal
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// delayCS turns milliseconds into GIF hundredths of a second (at least 1).
func delayCS(ms int) int { return max(1, ms/10) }

// EncodeFrames writes 32×8 frames as a looping GIF with one palette and the
// given frame delay, then adds each comment as a comment block.
func EncodeFrames(frames []frame.Frame, delayMs int, comments ...string) ([]byte, error) {
	if len(frames) == 0 {
		return nil, errors.New("no frames to encode")
	}
	p := newPalette()
	g := &gif.GIF{Config: image.Config{Width: frame.W, Height: frame.H}}
	for i := range frames {
		f := &frames[i]
		img, err := p.paletted(frame.W, frame.H, f.At)
		if err != nil {
			return nil, err
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, delayCS(delayMs))
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	data, err := encode(g, p.pal)
	if err != nil {
		return nil, err
	}
	for _, c := range comments {
		data = InsertComment(data, c)
	}
	return data, nil
}

// EncodeSprite writes a sprite as a looping GIF of its size; transparent
// pixels are black.
func EncodeSprite(s sprite.Sprite) ([]byte, error) {
	if len(s.Frames) == 0 {
		return nil, errors.New("no frames to encode")
	}
	p := newPalette()
	g := &gif.GIF{Config: image.Config{Width: s.W, Height: s.H}}
	for i, f := range s.Frames {
		img, err := p.paletted(s.W, s.H, f.At)
		if err != nil {
			return nil, err
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, delayCS(s.DelaysMs[i]))
	}
	return encode(g, p.pal)
}

// WithIntro returns a GIF that first plays the intro frames (32×8) at
// delayMs each, then the frames of an existing 32×8 GIF unchanged.
func WithIntro(data []byte, intro []frame.Frame, delayMs int) ([]byte, error) {
	orig, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if orig.Config.Width != frame.W || orig.Config.Height != frame.H {
		return nil, fmt.Errorf("the GIF is %dx%d; the clock needs %dx%d", orig.Config.Width, orig.Config.Height, frame.W, frame.H)
	}
	if len(intro) == 0 {
		return data, nil
	}
	p := newPalette()
	g := &gif.GIF{Config: image.Config{Width: frame.W, Height: frame.H}, LoopCount: orig.LoopCount}
	for i := range intro {
		img, err := p.paletted(frame.W, frame.H, intro[i].At)
		if err != nil {
			return nil, err
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, delayCS(delayMs))
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	for _, img := range g.Image {
		img.Palette = p.pal
	}
	g.Config.ColorModel = p.pal
	// The original frames keep their own palettes (written as local tables).
	g.Image = append(g.Image, orig.Image...)
	g.Delay = append(g.Delay, orig.Delay...)
	g.Disposal = append(g.Disposal, orig.Disposal...)
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// InsertComment adds a GIF comment extension just before the trailer byte.
func InsertComment(data []byte, comment string) []byte {
	ext := []byte{0x21, 0xFE}
	for rest := []byte(comment); len(rest) > 0; {
		n := min(255, len(rest))
		ext = append(ext, byte(n))
		ext = append(ext, rest[:n]...)
		rest = rest[n:]
	}
	ext = append(ext, 0)
	out := make([]byte, 0, len(data)+len(ext))
	out = append(out, data[:len(data)-1]...)
	out = append(out, ext...)
	return append(out, data[len(data)-1])
}

// Comments walks the GIF block structure and returns the text of every
// comment extension.
func Comments(data []byte) ([]string, error) {
	if len(data) < 13 || !bytes.HasPrefix(data, []byte("GIF8")) {
		return nil, errors.New("not a GIF file")
	}
	i := 13
	if data[10]&0x80 != 0 {
		i += 3 << ((data[10] & 7) + 1)
	}
	readBlocks := func() ([]byte, error) {
		var out []byte
		for {
			if i >= len(data) {
				return nil, errors.New("truncated GIF")
			}
			n := int(data[i])
			i++
			if n == 0 {
				return out, nil
			}
			if i+n > len(data) {
				return nil, errors.New("truncated GIF")
			}
			out = append(out, data[i:i+n]...)
			i += n
		}
	}
	var comments []string
	for i < len(data) {
		switch data[i] {
		case 0x3B:
			return comments, nil
		case 0x21:
			if i+1 >= len(data) {
				return nil, errors.New("truncated GIF")
			}
			label := data[i+1]
			i += 2
			body, err := readBlocks()
			if err != nil {
				return nil, err
			}
			if label == 0xFE {
				comments = append(comments, string(body))
			}
		case 0x2C:
			if i+10 > len(data) {
				return nil, errors.New("truncated GIF")
			}
			packed := data[i+9]
			i += 10
			if packed&0x80 != 0 {
				i += 3 << ((packed & 7) + 1)
			}
			i++
			if _, err := readBlocks(); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("bad GIF block 0x%02x at offset %d", data[i], i)
		}
	}
	return nil, errors.New("GIF has no trailer")
}
