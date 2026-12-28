package main

// Extension blog posts: ext/<name>/blog/*.md are posts on the pocketone.dev blog, /blog/<file name>, copied into
// (main)/blog beside the hand-written ones (only files sync wrote are ever removed there).

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const blogOut = "site/pb_pages/(main)/blog"

// loadBlog lists ext/<name>/blog/*.md (file names).
func loadBlog(root string, p *extension) {
	entries, err := os.ReadDir(filepath.Join(root, "ext", p.Name, "blog"))
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			p.blog = append(p.blog, e.Name())
		}
	}
}

// addBlogPages adds every extension's blog posts to pages (repo path -> site URL).
func addBlogPages(m *manifest, pages map[string]string) {
	for _, p := range m.Extensions {
		for _, f := range p.blog {
			pages["ext/"+p.Name+"/blog/"+f] = "/blog/" + strings.TrimSuffix(f, ".md")
		}
	}
}

// blogFiles returns the generated posts: repo path -> content.
func blogFiles(root string, m *manifest, rw *rewriter) (map[string]string, error) {
	out := map[string]string{}
	var broken []string
	for _, p := range m.Extensions {
		for _, f := range p.blog {
			src := "ext/" + p.Name + "/blog/" + f
			raw, err := os.ReadFile(filepath.Join(root, src))
			if err != nil {
				return nil, err
			}
			dst := blogOut + "/" + f
			if have, err := os.ReadFile(filepath.Join(root, dst)); err == nil && !strings.Contains(string(have), generatedPrefix) {
				return nil, fmt.Errorf("%s: %s is a hand-written post with the same name", src, dst)
			}
			body, bad := rw.sitePage(src, string(raw))
			broken = append(broken, bad...)
			out[dst] = withSource(body, src)
		}
	}
	if len(broken) > 0 {
		sort.Strings(broken)
		return nil, fmt.Errorf("broken links in extension blog posts:\n  %s", strings.Join(broken, "\n  "))
	}
	return out, nil
}

// checkPostDates fails when a post's date has no time: the blog sorts by it, and posts published on one day would be
// listed by title. out holds the generated posts, which replace what's on disk.
func checkPostDates(root string, out map[string]string) error {
	posts := map[string]string{}
	files, err := filepath.Glob(filepath.Join(root, blogOut, "*.md"))
	if err != nil {
		return err
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if !strings.Contains(string(raw), generatedPrefix) {
			posts[blogOut+"/"+filepath.Base(f)] = string(raw)
		}
	}
	for f, body := range out {
		if filepath.Dir(f) == blogOut {
			posts[f] = body
		}
	}
	var bad []string
	for f, body := range posts {
		if date := readFront(body)["date"]; !isPublishTime(date) {
			bad = append(bad, fmt.Sprintf("%s: date: %s", f, date))
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("a blog post's `date:` is when it's published, with the time and UTC offset, like %s:\n  %s",
			time.Now().Format(time.RFC3339), strings.Join(bad, "\n  "))
	}
	return nil
}

func isPublishTime(date string) bool {
	_, err := time.Parse(time.RFC3339, date)
	return err == nil
}
