package llmsearch

import (
	"fmt"
	stdhtml "html"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// search's logic as it was in Go, which blood/search replaced: logic_test.go holds the Blood one to it. Delete it, with
// those comparisons, once the logic is meant to change.

// skipDirs and skipFiles are left out of every folder, zip and repository.
var (
	skipDirs  = map[string]bool{"node_modules": true, "vendor": true, "__pycache__": true}
	skipFiles = map[string]bool{"package-lock.json": true, "yarn.lock": true, "pnpm-lock.yaml": true, "bun.lockb": true,
		"go.sum": true, "Cargo.lock": true, "composer.lock": true, "Gemfile.lock": true, "poetry.lock": true, "uv.lock": true}
)

// goSkipPath reports whether a file of a multi-file source is left out: in a dot folder (.git, .github) or one of
// skipDirs, a dotfile or lockfile, or matching one of exclude (against the whole path, the file name or any folder).
func goSkipPath(p string, exclude []string) bool {
	p = strings.TrimPrefix(strings.ReplaceAll(p, `\`, "/"), "/")
	if p == "" {
		return true
	}
	parts := strings.Split(p, "/")
	for i, part := range parts {
		if strings.HasPrefix(part, ".") || (i < len(parts)-1 && skipDirs[part]) {
			return true
		}
	}
	if skipFiles[parts[len(parts)-1]] {
		return true
	}
	for _, pat := range exclude {
		pat = strings.Trim(pat, "/")
		if pat == "" {
			continue
		}
		if ok, _ := path.Match(pat, p); ok || strings.HasPrefix(p, pat+"/") {
			return true
		}
		for _, part := range parts {
			if ok, _ := path.Match(pat, part); ok {
				return true
			}
		}
	}
	return false
}

// skipElements are left out of a page's text.
var skipElements = map[string]bool{"script": true, "style": true, "noscript": true, "svg": true, "nav": true,
	"footer": true, "template": true, "iframe": true, "form": true, "button": true, "head": false}

// goHTML is a page's readable text as Markdown: headings as #, list items as -, code blocks fenced, the
// title as front matter; scripts, styles, navigation and footers left out. Unlike the Go it replaced, no tag cuts a word:
// reference_test.go says what is right, and this holds broken pages to x/net's tokenizer.
func goHTML(src string) string {
	z := html.NewTokenizer(strings.NewReader(src))
	var b strings.Builder
	var title string
	skip, inTitle, inPre, space := 0, false, 0, false
	block := func(prefix string) {
		s := b.String()
		if s != "" && !strings.HasSuffix(s, "\n\n") {
			if strings.HasSuffix(s, "\n") {
				b.WriteString("\n")
			} else {
				b.WriteString("\n\n")
			}
		}
		b.WriteString(prefix)
	}
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			out := strings.TrimSpace(collapseBlankLines(b.String()))
			if title != "" {
				out = "---\ntitle: " + strings.ReplaceAll(strings.TrimSpace(title), "\n", " ") + "\n---\n\n" + out
			}
			return out + "\n"
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			start := tt != html.EndTagToken
			if skipElements[tag] {
				space = space || !slices.Contains([]string{"script", "style", "noscript", "iframe"}, tag)
				if tt == html.StartTagToken {
					skip++
				} else if tt == html.EndTagToken && skip > 0 {
					skip--
				}
				continue
			}
			if skip > 0 {
				continue
			}
			switch tag {
			case "title":
				inTitle = start
			case "h1", "h2", "h3", "h4", "h5", "h6":
				if start {
					block(strings.Repeat("#", int(tag[1]-'0')) + " ")
				} else {
					b.WriteString("\n\n")
				}
			case "p", "div", "section", "article", "main", "table", "tr", "blockquote", "ul", "ol", "dl", "dt", "dd",
				"header", "aside", "address", "figure", "figcaption", "details", "summary", "caption", "hr", "hgroup", "dialog", "fieldset",
				"legend", "option":
				block("")
			case "li":
				if start {
					block("- ")
				} else {
					space = true
				}
			case "br":
				b.WriteString("\n")
			case "pre":
				if start {
					inPre++
					block("```\n")
				} else if inPre > 0 {
					inPre--
					b.WriteString("\n```\n\n")
				}
			case "td", "th":
				if start {
					b.WriteString(" | ")
				} else {
					space = true
				}
			}
		case html.TextToken:
			if skip > 0 {
				continue
			}
			t := string(z.Text())
			if inTitle {
				title += t
				continue
			}
			if inPre > 0 {
				b.WriteString(t)
				continue
			}
			words := strings.Join(strings.Fields(t), " ")
			space = space || strings.TrimLeftFunc(t, unicode.IsSpace) != t
			if words == "" {
				continue
			}
			if s := b.String(); space && s != "" && !strings.HasSuffix(s, " ") && !strings.HasSuffix(s, "\n") {
				b.WriteString(" ")
			}
			b.WriteString(words)
			space = strings.TrimRightFunc(t, unicode.IsSpace) != t
		}
	}
}

func collapseBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, l := range lines {
		l = strings.TrimRight(l, " ")
		if strings.TrimSpace(l) == "" {
			blank++
			if blank > 1 {
				continue
			}
			l = ""
		} else {
			blank = 0
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// goCommit is a commit as a document: its subject as the title, then its body, author, date and the files it
// changed (as far as the shallow history reaches).
func goCommit(c commit) string {
	subject, body, _ := strings.Cut(strings.TrimSpace(c.Message), "\n")
	var b strings.Builder
	b.WriteString("# " + strings.TrimSpace(subject) + "\n\n")
	if body = strings.TrimSpace(body); body != "" {
		b.WriteString(body + "\n\n")
	}
	fmt.Fprintf(&b, "Commit %s by %s on %s.", c.Hash, c.Author, c.Date)
	if files := c.Files; len(files) > 0 {
		more := ""
		if len(files) > 50 {
			more = fmt.Sprintf(" and %d more", len(files)-50)
			files = files[:50]
		}
		b.WriteString("\n\nFiles: " + strings.Join(files, ", ") + more + ".")
	}
	return b.String()
}

// goIncluded reports whether a file is kept by a folder's include patterns (none keeps everything).
func goIncluded(p string, include []string) bool {
	if len(include) == 0 {
		return true
	}
	for _, pat := range include {
		pat = strings.Trim(pat, "/")
		if ok, _ := path.Match(pat, p); ok {
			return true
		}
		if ok, _ := path.Match(pat, path.Base(p)); ok {
			return true
		}
	}
	return false
}

var tagRe = regexp.MustCompile(`(?s)<[^>]*>`)
var blockTagRe = regexp.MustCompile(`(?i)</?(p|div|h[1-6]|li|ul|ol|br|tr|blockquote|pre)[^>]*>`)

// goRecord is a record as Markdown: the first field as its title, the others below it (editor fields' HTML as
// text).
func goRecord(values []fieldValue) string {
	var parts []string
	for i, f := range values {
		v := strings.TrimSpace(f.Text)
		if f.HTML {
			v = blockTagRe.ReplaceAllString(v, "\n\n")
			v = strings.TrimSpace(stdhtml.UnescapeString(tagRe.ReplaceAllString(v, "")))
		}
		if v == "" {
			continue
		}
		if i == 0 {
			v = "# " + strings.ReplaceAll(v, "\n", " ")
		}
		parts = append(parts, v)
	}
	return strings.Join(parts, "\n\n")
}

// goCommonTop is "dir/" when every path starts with the same top folder.
func goCommonTop(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	first, _, ok := strings.Cut(paths[0], "/")
	if !ok {
		return ""
	}
	for _, p := range paths[1:] {
		if !strings.HasPrefix(p, first+"/") {
			return ""
		}
	}
	return first + "/"
}

// goSourceName is a stored text file's name: the document's base name, with .txt when it has no extension.
func goSourceName(name string) string {
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	if path.Ext(base) == "" || len(base) > 100 {
		base = "document.txt"
	}
	return base
}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}_]+`)

// goTerms is a query as FTS5 terms: each word quoted (no operators from the user), any of them matching.
func goTerms(q string) string {
	words := wordRe.FindAllString(q, 32)
	for i, w := range words {
		words[i] = `"` + w + `"`
	}
	return strings.Join(words, " OR ")
}

// goPageURL fills a URL pattern's {path} with a file's path without its extension; an index file is its folder
// ("guides/index.md" is "guides", the folder's own "index.md" is ""). "" when there's no pattern.
func goPageURL(pattern, file string) string {
	if pattern == "" {
		return ""
	}
	p := strings.TrimSuffix(file, path.Ext(file))
	if p == "index" {
		p = ""
	} else {
		p = strings.TrimSuffix(p, "/index")
	}
	u := strings.ReplaceAll(pattern, "{path}", p)
	if p == "" && strings.Contains(pattern, "/{path}") {
		u = strings.Replace(pattern, "/{path}", "", 1)
		if u == "" {
			u = "/"
		}
	}
	return u
}

var codeExts = map[string]bool{
	".go": true, ".js": true, ".mjs": true, ".cjs": true, ".ts": true, ".tsx": true, ".jsx": true, ".py": true,
	".rb": true, ".rs": true, ".java": true, ".kt": true, ".swift": true, ".c": true, ".h": true, ".cc": true,
	".cpp": true, ".hpp": true, ".cs": true, ".php": true, ".sh": true, ".bash": true, ".zsh": true, ".sql": true,
	".lua": true, ".dart": true, ".scala": true, ".svelte": true, ".vue": true, ".css": true, ".scss": true,
	".html": true, ".ejs": true, ".ets": true, ".yaml": true, ".yml": true, ".toml": true, ".json": true,
}

// goKindOf is the splitter for a document name.
func goKindOf(name string) string {
	ext := strings.ToLower(path.Ext(name))
	switch {
	case ext == ".md" || ext == ".mdx" || ext == ".markdown":
		return KindMarkdown
	case codeExts[ext]:
		return KindCode
	}
	return KindText
}
