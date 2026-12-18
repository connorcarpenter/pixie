// Package icons is the icon registry (spec §5.6): built-in .pix icons,
// overridden by name by the user's .pix and .gif icons, and paths given
// on the command line.
package icons

import (
	"fmt"
	"slices"
	"strings"

	"github.com/connorcarpenter/pixie/internal/core/gifcodec"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
	"github.com/connorcarpenter/pixie/internal/port"
)

// Source says where an icon comes from.
type Source string

const (
	BuiltIn Source = "built-in"
	User    Source = "user"
	File    Source = "file"
)

// Icon is a resolved icon.
type Icon struct {
	Name   string
	Source Source
	Sprite sprite.Sprite
	GIF    []byte // what is uploaded to the clock
}

// Registry finds icons. Builtin holds the embedded .pix files by file
// name; User may be nil.
type Registry struct {
	Builtin map[string][]byte
	User    port.UserFiles
}

// IsPath reports whether an --icon value names a file rather than an icon.
func IsPath(v string) bool {
	return strings.Contains(v, "/") || strings.HasSuffix(v, ".gif") || strings.HasSuffix(v, ".pix")
}

// entry is a source file of an icon.
type entry struct {
	file   string
	data   []byte
	source Source
}

// entries returns every icon by name; user icons win.
func (r Registry) entries() (map[string]entry, error) {
	out := map[string]entry{}
	for file, data := range r.Builtin {
		out[strings.TrimSuffix(file, ".pix")] = entry{file, data, BuiltIn}
	}
	if r.User == nil {
		return out, nil
	}
	user, err := r.User.Icons()
	if err != nil {
		return nil, fmt.Errorf("read user icons: %w", err)
	}
	// .pix wins over .gif of the same name, so the result is stable.
	files := slices.Sorted(func(yield func(string) bool) {
		for f := range user {
			if !yield(f) {
				return
			}
		}
	})
	slices.SortStableFunc(files, func(a, b string) int {
		return strings.Compare(ext(a), ext(b)) // .gif first, so .pix wins
	})
	for _, f := range files {
		ext := ext(f)
		if ext != ".pix" && ext != ".gif" {
			continue
		}
		out[strings.TrimSuffix(f, ext)] = entry{f, user[f], User}
	}
	return out, nil
}

// ext returns the file extension, with the dot.
func ext(f string) string {
	if i := strings.LastIndexByte(f, '.'); i >= 0 {
		return f[i:]
	}
	return ""
}

// List returns every icon, sorted by name.
func (r Registry) List() ([]Icon, error) {
	es, err := r.entries()
	if err != nil {
		return nil, err
	}
	var out []Icon
	for name, e := range es {
		ic, err := load(name, e)
		if err != nil {
			return nil, err
		}
		out = append(out, ic)
	}
	slices.SortFunc(out, func(a, b Icon) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Find returns the icon with the name or, if the value is a path, the
// file at that path.
func (r Registry) Find(value string) (Icon, error) {
	if IsPath(value) {
		if r.User == nil {
			return Icon{}, fmt.Errorf("icon %s: no file access", value)
		}
		data, err := r.User.ReadFile(value)
		if err != nil {
			return Icon{}, fmt.Errorf("icon: %w", err)
		}
		ic, err := load(value, entry{value, data, File})
		if err != nil {
			return Icon{}, err
		}
		return ic, nil
	}
	es, err := r.entries()
	if err != nil {
		return Icon{}, err
	}
	e, ok := es[value]
	if !ok {
		names := slices.Sorted(func(yield func(string) bool) {
			for n := range es {
				if !yield(n) {
					return
				}
			}
		})
		return Icon{}, fmt.Errorf("no icon %q; icons: %s (or give the path of a .gif or .pix file)", value, strings.Join(names, ", "))
	}
	return load(value, e)
}

// GIF returns the GIF to upload for an --icon value; "" means no icon.
func (r Registry) GIF(value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	ic, err := r.Find(value)
	if err != nil {
		return nil, err
	}
	return ic.GIF, nil
}

func load(name string, e entry) (Icon, error) {
	ic := Icon{Name: name, Source: e.source}
	var err error
	if strings.HasSuffix(e.file, ".pix") {
		if ic.Sprite, err = sprite.ParsePix(e.data); err != nil {
			return Icon{}, fmt.Errorf("icon %s: %w", e.file, err)
		}
		if ic.GIF, err = gifcodec.EncodeSprite(ic.Sprite); err != nil {
			return Icon{}, fmt.Errorf("icon %s: %w", e.file, err)
		}
		return ic, nil
	}
	if ic.Sprite, err = gifcodec.DecodeSprite(e.data); err != nil {
		return Icon{}, fmt.Errorf("icon %s: not a GIF: %w", e.file, err)
	}
	ic.GIF = e.data
	return ic, nil
}

// Art draws the first frame of the sprite as text, one character per
// pixel: '.' for black, and a letter per colour, with a legend.
func Art(s sprite.Sprite) string {
	if len(s.Frames) == 0 {
		return ""
	}
	const keys = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	key := map[uint32]byte{}
	var legend []string
	var b strings.Builder
	img := s.Frames[0]
	for y := range img.H {
		for x := range img.W {
			c := img.At(x, y)
			v := c.RGB24()
			if v == 0 {
				b.WriteByte('.')
				continue
			}
			k, ok := key[v]
			if !ok {
				k = '#'
				if len(key) < len(keys) {
					k = keys[len(key)]
				}
				key[v] = k
				legend = append(legend, fmt.Sprintf("%c %s", k, c.Hex()))
			}
			b.WriteByte(k)
		}
		b.WriteByte('\n')
	}
	if len(legend) > 0 {
		b.WriteString(strings.Join(legend, "\n"))
		b.WriteByte('\n')
	}
	return b.String()
}
