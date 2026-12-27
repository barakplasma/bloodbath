package main

import (
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const pagesDir = "../pb_pages"

// Link previews: X shows no card without twitter:card, and the layout says every preview image is 1200x630.
func TestSocialTags(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(pagesDir, "+layout.ejs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{
		`name="twitter:card" content="summary_large_image"`,
		`name="twitter:site" content="@benallfree"`,
		`name="twitter:creator" content="@benallfree"`,
		`property="og:type"`,
		`property="og:title"`,
		`property="og:description"`,
		`property="og:url"`,
		`property="og:image" content="https://pocketone.dev`,
	} {
		if !strings.Contains(string(raw), tag) {
			t.Errorf("+layout.ejs has no %s", tag)
		}
	}
}

func TestSocialImages(t *testing.T) {
	checkSocialImage(t, "+layout.ejs", filepath.Join(pagesDir, "assets/social.png"))

	image := regexp.MustCompile(`(?m)^image:\s*["']?([^"'\s]+)`)
	err := filepath.WalkDir(pagesDir, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(file, ".md") {
			return err
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		parts := strings.SplitN(string(raw), "---\n", 3)
		if len(parts) < 3 || parts[0] != "" {
			return nil
		}
		m := image.FindStringSubmatch(parts[1])
		if m == nil {
			return nil
		}
		// The site serves both pb_pages/<path> and pb_pages/(main)/<path>
		found := filepath.Join(pagesDir, "(main)", m[1])
		if _, err := os.Stat(found); err != nil {
			found = filepath.Join(pagesDir, m[1])
		}
		checkSocialImage(t, file, found)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkSocialImage(t *testing.T, page, file string) {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Errorf("%s: %v", page, err)
		return
	}
	defer f.Close()
	c, err := png.DecodeConfig(f)
	if err != nil {
		t.Errorf("%s: %s: %v", page, file, err)
		return
	}
	if c.Width != 1200 || c.Height != 630 {
		t.Errorf("%s: %s is %dx%d, want 1200x630", page, file, c.Width, c.Height)
	}
}
