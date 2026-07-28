package rag

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// h1RE matches the first-level markdown heading ("# Title", not "## Title"):
// exactly one '#', required whitespace, then the title text with trailing
// whitespace stripped.
var h1RE = regexp.MustCompile(`(?m)^#[ \t]+(.+?)[ \t]*$`)

// LoadCorpus reads every ".md" file directly inside dir into a Document,
// sorted by filename for a deterministic, reproducible load order.
//
// dir may be relative or absolute. A relative dir is resolved against
// labkit.RepoRoot() (the directory containing this repo's go.mod), so the
// lab works regardless of the caller's current working directory — the same
// convention labkit.RepoRoot's own doc comment describes for the Lab 05
// corpus.
func LoadCorpus(dir string) ([]Document, error) {
	root := dir
	if !filepath.IsAbs(dir) {
		repoRoot, err := labkit.RepoRoot()
		if err != nil {
			return nil, fmt.Errorf("rag: resolve repo root to load corpus dir %q: %w", dir, err)
		}
		root = filepath.Join(repoRoot, dir)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("rag: read corpus dir %q: %w", root, err)
	}

	// os.ReadDir already returns entries sorted by filename, which is what
	// gives LoadCorpus a stable, reproducible document order; the explicit
	// sort.Strings below only guards against that guarantee changing under
	// us, it does not do the primary ordering work.
	var names []string
	for _, e := range entries {
		if e.IsDir() || strings.ToLower(filepath.Ext(e.Name())) != ".md" {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	docs := make([]Document, 0, len(names))
	for _, name := range names {
		path := filepath.Join(root, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("rag: read %q: %w", path, err)
		}

		body := string(data)
		id := strings.TrimSuffix(name, filepath.Ext(name))
		title := extractTitle(body)
		if title == "" {
			title = id
		}

		docs = append(docs, Document{
			ID:     id,
			Title:  title,
			Source: name,
			Body:   body,
		})
	}
	return docs, nil
}

// extractTitle returns the text of the first H1 ("# ...") heading in body,
// or "" if there is none. A "## ..." heading does not match: the character
// right after the single leading '#' must be whitespace, and in "##" it is
// another '#'.
func extractTitle(body string) string {
	m := h1RE.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return m[1]
}
