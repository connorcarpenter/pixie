// Package archtest checks the layer rules of spec §3.1 on the source tree:
// import allowlists per package tree, banned calls, and the extra
// determinism rules for apps and the lockstep-safe core packages.
package archtest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Module is the module path of this repository.
const Module = "github.com/connorcarpenter/pixie"

// Legacy lists packages (relative to internal/) that predate the layers and
// are skipped until they are retired. The list must be empty at the end.
var Legacy = []string{
	"tz", "health", "device", "device/devicetest", "doctor", "flash", "preview",
}

// Finding is one rule violation.
type Finding struct {
	File string // slash path relative to the checked root
	Line int
	Rule string
}

func (f Finding) String() string { return fmt.Sprintf("%s:%d: %s", f.File, f.Line, f.Rule) }

// coreStd is the std allowlist of internal/core/... (spec §3.1).
var coreStd = []string{
	"bytes", "cmp", "encoding/*", "errors", "fmt", "hash/*", "crypto/sha256",
	"image", "image/color", "image/gif", "io", "iter", "maps", "math",
	"math/bits", "net/netip", "net/url", "regexp", "slices", "sort",
	"strconv", "strings", "time", "unicode/*",
}

// appsStd is the std allowlist of apps and the lockstep-safe core.
var appsStd = []string{"errors", "fmt", "math/bits", "slices", "strconv", "strings", "unicode/*"}

var portStd = append(slices.Clone(coreStd), "context")

var usecaseStd = append(slices.Clone(coreStd), "context", "sync", "log/slog")

// lockstep is the closed lockstep-safe core set (relative to internal/).
var lockstep = []string{
	"core/frame", "core/font", "core/sprite", "core/input", "core/appkit", "core/prng", "core/rtttl",
}

// bannedCalls are package-qualified names banned in core, apps, port and
// usecase. time.Local is banned as an identifier, not only as a call.
var bannedCalls = map[string][]string{
	"time": {"Now", "Since", "Until", "Sleep", "After", "Tick", "NewTimer", "NewTicker",
		"AfterFunc", "LoadLocation", "LoadLocationFromTZData", "Local"},
	"fmt": {"Print", "Printf", "Println"},
}

// Check walks root/internal and returns every violation, sorted.
// Directories named testdata and the Legacy packages are skipped.
func Check(root string, legacy []string) ([]Finding, error) {
	var out []Finding
	base := filepath.Join(root, "internal")
	err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		relDir, err := filepath.Rel(base, filepath.Dir(p))
		if err != nil {
			return err
		}
		pkg := filepath.ToSlash(relDir)
		if slices.Contains(legacy, pkg) {
			return nil
		}
		relFile, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		fs, err := checkFile(p, filepath.ToSlash(relFile), pkg)
		out = append(out, fs...)
		return err
	})
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Rule < out[j].Rule
	})
	return out, err
}

// under reports whether pkg is tree or inside it.
func under(pkg, tree string) bool { return pkg == tree || strings.HasPrefix(pkg, tree+"/") }

func inLockstep(pkg string) bool {
	for _, l := range lockstep {
		if under(pkg, l) {
			return true
		}
	}
	return false
}

// matchStd reports whether the std import path matches the allowlist.
func matchStd(imp string, list []string) bool {
	for _, a := range list {
		if strings.HasSuffix(a, "/*") {
			if strings.HasPrefix(imp, strings.TrimSuffix(a, "*")) {
				return true
			}
		} else if imp == a {
			return true
		}
	}
	return false
}

func isStd(imp string) bool { return !strings.Contains(strings.SplitN(imp, "/", 2)[0], ".") }

// adapterRoot returns the adapter name, e.g. "awtrixhttp" for
// adapter/awtrixhttp/awtrixtest.
func adapterRoot(pkg string) string {
	parts := strings.Split(pkg, "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

// importRule returns the violated rule for importing imp from pkg, or "".
func importRule(pkg, imp string) string {
	internalPrefix := Module + "/internal/"
	switch {
	case under(pkg, "core"), under(pkg, "apps"), pkg == "port" || strings.HasPrefix(pkg, "port/"), under(pkg, "usecase"):
	case under(pkg, "adapter"):
		if !strings.HasPrefix(imp, internalPrefix) {
			return ""
		}
		dep := strings.TrimPrefix(imp, internalPrefix)
		if under(dep, "usecase") || under(dep, "cli") {
			return "adapter imports " + dep
		}
		if under(dep, "adapter") && adapterRoot(dep) != adapterRoot(pkg) {
			return "adapter imports another adapter " + dep
		}
		return ""
	default:
		return "" // cli, archtest and anything outside the layers
	}

	lock := inLockstep(pkg)
	app := under(pkg, "apps")
	if isStd(imp) {
		var list []string
		switch {
		case app || lock:
			list = appsStd
		case under(pkg, "core"):
			list = coreStd
		case under(pkg, "usecase"), strings.HasPrefix(pkg, "port/"):
			list = usecaseStd
		default:
			list = portStd
		}
		if !matchStd(imp, list) {
			if (app || lock) && (imp == "time" || imp == "math") {
				return "lockstep: imports " + imp
			}
			return "import not allowed: " + imp
		}
		return ""
	}
	if !strings.HasPrefix(imp, internalPrefix) {
		return "import not allowed: " + imp
	}
	dep := strings.TrimPrefix(imp, internalPrefix)
	switch {
	case app || lock:
		// The lockstep set is closed: only itself (and, for apps, other apps).
		if inLockstep(dep) || (app && under(dep, "apps")) {
			return ""
		}
	case under(pkg, "core"):
		if under(dep, "core") {
			return ""
		}
	case under(pkg, "usecase"):
		if under(dep, "core") || under(dep, "apps") || dep == "port" || under(dep, "usecase") {
			return ""
		}
	default: // port; its fakes (port/porttest) may also import port
		if under(dep, "core") || (strings.HasPrefix(pkg, "port/") && dep == "port") {
			return ""
		}
	}
	return "import not allowed: internal/" + dep
}

func checkFile(abs, rel, pkg string) ([]Finding, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, abs, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var out []Finding
	add := func(pos token.Pos, rule string) {
		out = append(out, Finding{File: rel, Line: fset.Position(pos).Line, Rule: rule})
	}

	names := map[string]string{} // local name -> import path
	var dots []string            // import paths imported with "."
	for _, is := range f.Imports {
		imp, _ := strconv.Unquote(is.Path.Value)
		if r := importRule(pkg, imp); r != "" {
			add(is.Pos(), r)
		}
		switch {
		case is.Name == nil:
			names[path.Base(imp)] = imp
		case is.Name.Name == ".":
			dots = append(dots, imp)
		case is.Name.Name != "_":
			names[is.Name.Name] = imp
		}
	}

	restricted := under(pkg, "core") || under(pkg, "apps") || pkg == "port" || strings.HasPrefix(pkg, "port/") || under(pkg, "usecase")
	if !restricted {
		return out, nil
	}
	lock := inLockstep(pkg) || under(pkg, "apps")
	app := under(pkg, "apps")

	banned := func(imp, name string) bool { return slices.Contains(bannedCalls[imp], name) }
	var visit func(ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			// Only the left side can name a package; the selected name
			// must not be mistaken for a dot-imported identifier.
			id, ok := n.X.(*ast.Ident)
			imp, isPkg := "", false
			if ok {
				imp, isPkg = names[id.Name]
			}
			if !isPkg {
				ast.Inspect(n.X, visit)
				return false
			}
			if banned(imp, n.Sel.Name) {
				add(n.Pos(), "banned: "+imp+"."+n.Sel.Name)
			}
			if lock && imp == "strconv" && (n.Sel.Name == "ParseFloat" || n.Sel.Name == "FormatFloat") {
				add(n.Pos(), "lockstep: strconv."+n.Sel.Name)
			}
			return false
		case *ast.Field:
			// Field and parameter names are declarations, not uses.
			if n.Type != nil {
				ast.Inspect(n.Type, visit)
			}
			return false
		case *ast.KeyValueExpr:
			// A key may be a struct field name.
			if _, ok := n.Key.(*ast.Ident); !ok {
				ast.Inspect(n.Key, visit)
			}
			ast.Inspect(n.Value, visit)
			return false
		case *ast.FuncDecl:
			if n.Recv != nil {
				ast.Inspect(n.Recv, visit)
			}
			ast.Inspect(n.Type, visit)
			if n.Body != nil {
				ast.Inspect(n.Body, visit)
			}
			return false
		case *ast.Ident:
			for _, imp := range dots {
				if banned(imp, n.Name) {
					add(n.Pos(), "banned: "+imp+"."+n.Name)
				}
			}
			if lock && (n.Name == "float32" || n.Name == "float64") {
				add(n.Pos(), "lockstep: "+n.Name)
			}
		case *ast.BasicLit:
			if lock && (n.Kind == token.FLOAT || n.Kind == token.IMAG) {
				add(n.Pos(), "lockstep: float literal")
			}
		case *ast.GoStmt:
			if app {
				add(n.Pos(), "apps: go statement")
			}
		case *ast.SelectStmt:
			if app {
				add(n.Pos(), "apps: select statement")
			}
		case *ast.ChanType:
			if app {
				add(n.Pos(), "apps: chan type")
			}
		}
		return true
	}
	ast.Inspect(f, visit)
	return out, nil
}
