package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func containsPersianText(value string) bool {
	for _, r := range value {
		if (r >= 0x0600 && r <= 0x06FF) || (r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF) {
			return true
		}
	}
	return false
}

// Persian bot copy belongs in messages.go (and in entertainment/messages.go
// for the separate entertainment package), not inline in implementation files.
func TestPersianTextIsCentralized(t *testing.T) {
	for _, dir := range []string{
		".",
		filepath.Join("..", "..", "management"),
		filepath.Join("..", "..", "group"),
		filepath.Join("..", "..", "features"),
		filepath.Join("..", "..", "entertainment"),
		filepath.Join("..", "..", "guide"),
		filepath.Join("..", "..", "core"),
	} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatalf("list Go files in %q: %v", dir, err)
		}
		for _, path := range files {
			base := filepath.Base(path)
			if strings.HasSuffix(base, "_test.go") || base == "messages.go" {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Errorf("parse %s: %v", path, err)
				continue
			}
			ast.Inspect(file, func(node ast.Node) bool {
				literal, ok := node.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Errorf("unquote string in %s: %v", path, err)
					return true
				}
				if containsPersianText(value) {
					t.Errorf("%s still contains inline Persian text; move it to %s/messages.go", path, dir)
				}
				return true
			})
		}
	}
}
