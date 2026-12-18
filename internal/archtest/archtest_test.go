package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTree checks the real source tree.
func TestTree(t *testing.T) {
	got, err := Check(filepath.Join("..", ".."), Legacy)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got {
		t.Error(f)
	}
}

// TestCases runs the checker on each testdata tree and compares with want.txt.
func TestCases(t *testing.T) {
	dirs, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		t.Run(d.Name(), func(t *testing.T) {
			root := filepath.Join("testdata", d.Name())
			want, err := os.ReadFile(filepath.Join(root, "want.txt"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Check(root, []string{"scene"})
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, f := range got {
				lines = append(lines, f.String())
			}
			g, w := strings.Join(lines, "\n"), strings.TrimSpace(string(want))
			if g != w {
				t.Errorf("findings:\n%s\nwant:\n%s", g, w)
			}
		})
	}
}
