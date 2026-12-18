// Command gengifs renders the built-in scenes into the gifs folder.
//
// Usage: go run ./cmd/gengifs
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/connorcarpenter/pixie"
	"github.com/connorcarpenter/pixie/internal/core/scene"
)

// main writes every built-in scene to the gifs folder.
func main() {
	art, err := pixie.SceneArt()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for file, s := range scene.Scenes() {
		data, err := s.Encode(art)
		if err == nil {
			err = os.WriteFile(filepath.Join("gifs", file), data, 0o644)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, file+":", err)
			os.Exit(1)
		}
		fmt.Printf("wrote gifs/%s (%d bytes)\n", file, len(data))
	}
}
