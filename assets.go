// Package pixie holds the files that the pixie CLI embeds: the firmware
// images it writes to the clock, and the .pix art of scenes and icons.
package pixie

import (
	"embed"
	"io/fs"
	"path"

	"github.com/connorcarpenter/pixie/internal/core/gifcodec"
	"github.com/connorcarpenter/pixie/internal/core/scene"
	"github.com/connorcarpenter/pixie/internal/core/sprite"
	"github.com/connorcarpenter/pixie/internal/flash"
)

//go:embed assets/scenes/*.pix assets/icons/*.pix
var assets embed.FS

// pixFiles returns the .pix files in an assets folder, keyed by file name.
func pixFiles(dir string) (map[string][]byte, error) {
	names, err := fs.Glob(assets, path.Join("assets", dir, "*.pix"))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, n := range names {
		data, err := assets.ReadFile(n)
		if err != nil {
			return nil, err
		}
		files[path.Base(n)] = data
	}
	return files, nil
}

// SceneArt returns the figure art of the built-in scenes.
func SceneArt() (scene.Art, error) {
	files, err := pixFiles("scenes")
	if err != nil {
		return nil, err
	}
	return scene.ParseArt(files)
}

// IconFiles returns the built-in icons as .pix sources, keyed by file name.
func IconFiles() (map[string][]byte, error) { return pixFiles("icons") }

// HeartIcon returns the built-in beating heart icon as an 8×8 GIF.
func HeartIcon() ([]byte, error) {
	data, err := assets.ReadFile("assets/icons/heart.pix")
	if err != nil {
		return nil, err
	}
	s, err := sprite.ParsePix(data)
	if err != nil {
		return nil, err
	}
	return gifcodec.EncodeSprite(s)
}

var (
	//go:embed backup/tc001-stock-1.7.6.bin
	stockImage []byte
	//go:embed firmware/awtrix3/bootloader.bin
	awtrixBootloader []byte
	//go:embed firmware/awtrix3/partitions.bin
	awtrixPartitions []byte
	//go:embed firmware/awtrix3/boot_app0.bin
	awtrixBootApp0 []byte
	//go:embed firmware/awtrix3/ulanzi_TC001_0.98.bin
	awtrixApp []byte
)

// AwtrixVersion is the AWTRIX 3 release in firmware/awtrix3.
const AwtrixVersion = "0.98"

// StockVersion is the stock Ulanzi firmware version in backup/.
const StockVersion = "1.7.6"

// StockParts returns the full-flash image of the stock firmware, without Wi-Fi credentials.
func StockParts() []flash.Part {
	return []flash.Part{{Offset: 0, Name: "tc001-stock.bin", Data: stockImage}}
}

// AwtrixParts returns the AWTRIX 3 images at the offsets of its flasher
// manifest, then blanks for the nvs partition (Wi-Fi settings) and the first
// two LittleFS blocks, so AWTRIX starts in setup mode and formats its files.
func AwtrixParts() []flash.Part {
	return []flash.Part{
		{Offset: 0x1000, Name: "bootloader.bin", Data: awtrixBootloader},
		{Offset: 0x8000, Name: "partitions.bin", Data: awtrixPartitions},
		{Offset: 0xe000, Name: "boot_app0.bin", Data: awtrixBootApp0},
		{Offset: 0x10000, Name: "awtrix3.bin", Data: awtrixApp},
		flash.Blank("nvs-blank.bin", 0x9000, 0x5000),
		flash.Blank("littlefs-blank.bin", 0x290000, 0x2000),
	}
}
