package mcpv1_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	mcpv1 "pocketone.dev/ext/contracts/mcp/v1"
	"pocketone.dev/ext/extkit"
)

const blogMD = "---\nname: blog\ndescription: Post to the blog.\nlicense: MIT\nupdated: 2026-01-02\nmetadata:\n  version: \"1.0\"\n---\n\n# Blog\n\nSee references/fields.md.\n"

func newApp(t *testing.T) *tests.TestApp {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	return app
}

func write(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for p, text := range files {
		f := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func one(t *testing.T, app core.App, s mcpv1.Skill) *mcpv1.ServedSkill {
	t.Helper()
	if err := mcpv1.AddSkill(app, s); err != nil {
		t.Fatal(err)
	}
	list := mcpv1.Skills(app)
	if len(list) != 1 {
		t.Fatalf("want one skill, got %d", len(list))
	}
	return list[0]
}

func paths(s *mcpv1.ServedSkill) string {
	var out []string
	for _, f := range s.Files {
		out = append(out, f.Path)
	}
	return strings.Join(out, " ")
}

// checkDigests: every listed digest and size is of the bytes Read returns.
func checkDigests(t *testing.T, s *mcpv1.ServedSkill) {
	t.Helper()
	for _, f := range s.Files {
		_, data, err := s.Read(f.Path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if f.Digest != "sha256:"+hex.EncodeToString(sum[:]) || f.Size != int64(len(data)) {
			t.Errorf("%s: digest or size isn't of the bytes served", f.Path)
		}
	}
}

func TestSkillFolder(t *testing.T) {
	outside := write(t, t.TempDir(), map[string]string{"secret.txt": "secret"})
	dir := write(t, t.TempDir(), map[string]string{
		"SKILL.md": blogMD, "references/fields.md": "# Fields\n", "assets/my logo.png": "\x89PNG\xff",
		".env": "KEY=1", ".git/config": "x", "references/.hidden.md": "x",
	})
	for link, target := range map[string]string{"link.txt": filepath.Join(outside, "secret.txt"), "linked": outside, "inner.md": "SKILL.md"} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	s := one(t, newApp(t), mcpv1.Skill{Path: dir})
	if got := paths(s); got != "SKILL.md assets/my logo.png references/fields.md" {
		t.Fatalf("files: %s", got)
	}
	if s.Name != "blog" || s.Description != "Post to the blog." || s.Frontmatter["license"] != "MIT" ||
		s.Frontmatter["updated"] != "2026-01-02" || s.Frontmatter["metadata"].(map[string]any)["version"] != "1.0" {
		t.Fatalf("front matter: %v", s.Frontmatter)
	}
	if _, md, _ := s.Read("SKILL.md"); string(md) != blogMD {
		t.Fatalf("SKILL.md isn't served as written:\n%s", md)
	}
	if f, _ := s.File("assets/my logo.png"); f.Text || f.MIMEType != "image/png" {
		t.Fatalf("png: %+v", f)
	}
	checkDigests(t, s)
	for _, p := range []string{"", ".", "..", "../secret.txt", "references/../../secret.txt", "references/../SKILL.md", "/etc/hosts",
		filepath.Join(outside, "secret.txt"), "link.txt", "linked/secret.txt", "inner.md", ".env", ".git/config",
		"references/.hidden.md", "references", "SKILL.md/", "skill.md"} {
		if _, data, err := s.Read(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Read(%q) = %q, %v", p, data, err)
		}
	}
}

// A listed file replaced by a link out of the folder is not followed.
func TestSkillFileBecomesLink(t *testing.T) {
	outside := write(t, t.TempDir(), map[string]string{"secret.txt": "secret"})
	dir := write(t, t.TempDir(), map[string]string{"SKILL.md": blogMD, "a.md": "a"})
	s := one(t, newApp(t), mcpv1.Skill{Path: dir})
	if err := os.Remove(filepath.Join(dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	if _, data, err := s.Read("a.md"); err == nil {
		t.Fatalf("read through the link: %q", data)
	}
}

func TestSkillChanges(t *testing.T) {
	app := newApp(t)
	dir := write(t, t.TempDir(), map[string]string{"SKILL.md": blogMD, "a.md": "one"})
	before := one(t, app, mcpv1.Skill{Path: dir})
	write(t, dir, map[string]string{"a.md": "two, longer", "b.md": "new"})
	after := mcpv1.Skills(app)[0]
	if paths(after) != "SKILL.md a.md b.md" || after.Files[0] != before.Files[0] || after.Files[1].Digest == before.Files[1].Digest {
		t.Fatalf("after a change: %+v", after.Files)
	}
	checkDigests(t, after)
	// a skill that breaks is left out, and comes back when it's repaired
	write(t, dir, map[string]string{"SKILL.md": "---\nname: [\n---\n"})
	if n := len(mcpv1.Skills(app)); n != 0 {
		t.Fatalf("a broken skill is served (%d)", n)
	}
	write(t, dir, map[string]string{"SKILL.md": blogMD})
	if n := len(mcpv1.Skills(app)); n != 1 {
		t.Fatalf("a repaired skill is missing (%d)", n)
	}
}

// A file changed without a new size or modification time, as a copy that keeps times can do.
func TestSkillChangesWithSameStamp(t *testing.T) {
	app := newApp(t)
	dir := write(t, t.TempDir(), map[string]string{"SKILL.md": blogMD, "a.md": "one"})
	before := one(t, app, mcpv1.Skill{Path: dir})
	for file, text := range map[string]string{"a.md": "two", "SKILL.md": strings.Replace(blogMD, "Post to", "Mail to", 1)} {
		p := filepath.Join(dir, file)
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		write(t, dir, map[string]string{file: text})
		if err := os.Chtimes(p, info.ModTime(), info.ModTime()); err != nil {
			t.Fatal(err)
		}
	}
	// a skill listed before the change describes the bytes it reads now
	f, data, err := before.Read("a.md")
	sum := sha256.Sum256(data)
	if err != nil || string(data) != "two" || f.Digest != "sha256:"+hex.EncodeToString(sum[:]) {
		t.Errorf("read %q, %+v, %v", data, f, err)
	}
	after := mcpv1.Skills(app)[0]
	checkDigests(t, after)
	if _, data, _ := after.Read("a.md"); string(data) != "two" || after.Description != "Mail to the blog." {
		t.Errorf("after the change: %q, %q", data, after.Description)
	}
}

// A listed file, or its folder, replaced by a link to something hidden in the skill's own folder is not followed.
func TestSkillFileBecomesLinkToHidden(t *testing.T) {
	files := map[string]string{"SKILL.md": blogMD, "a.md": "a", "sub/b.md": "b", ".hidden": "secret", ".sub/b.md": "secret"}
	for listed, target := range map[string]string{"a.md": ".hidden", "sub": ".sub"} {
		dir := write(t, t.TempDir(), files)
		s := one(t, newApp(t), mcpv1.Skill{Path: dir})
		if err := os.RemoveAll(filepath.Join(dir, listed)); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, listed)); err != nil {
			t.Fatal(err)
		}
		file := listed
		if listed == "sub" {
			file = "sub/b.md"
		}
		if _, data, err := s.Read(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: read through the link: %q, %v", file, data, err)
		}
	}
}

// swapFS is a folder where a.md is a link to .hidden only at the moment it's opened.
type swapFS struct {
	fs.ReadLinkFS
	on *bool
}

func (s swapFS) Open(p string) (fs.File, error) {
	if *s.on && p == "a.md" {
		p = ".hidden"
	}
	return s.ReadLinkFS.Open(p)
}

func TestSkillFileSwappedWhileOpened(t *testing.T) {
	dir := write(t, t.TempDir(), map[string]string{"SKILL.md": blogMD, "a.md": "a", ".hidden": "secret"})
	on := false
	s := one(t, newApp(t), mcpv1.Skill{FS: swapFS{os.DirFS(dir).(fs.ReadLinkFS), &on}})
	if _, data, err := s.Read("a.md"); string(data) != "a" || err != nil {
		t.Fatalf("a.md: %q, %v", data, err)
	}
	on = true
	if _, data, err := s.Read("a.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read the hidden file: %q, %v", data, err)
	}
}

// The front matter always says the name and description the skill is listed under.
func TestSkillFrontmatterFilledIn(t *testing.T) {
	for name, s := range map[string]mcpv1.Skill{
		"body without front matter": {Name: "blog", Description: "Say: \"hi\"", Body: "# Blog\n"},
		"other values":              {Name: "blog", Description: "Say: \"hi\"", Body: "---\nname: old\ndescription: Old.\nlicense: MIT\n---\n# Blog\n"},
		"windows line ends":         {Name: "blog", Description: "Say: \"hi\"", Body: "---\r\nname: old\r\n---\r\n# Blog\n"},
		"empty front matter":        {Name: "blog", Description: "Say: \"hi\"", Body: "---\n---\n# Blog\n"},
	} {
		t.Run(name, func(t *testing.T) {
			got := one(t, newApp(t), s)
			_, md, _ := got.Read("SKILL.md")
			if !strings.HasPrefix(string(md), "---\n") || !strings.HasSuffix(string(md), "---\n# Blog\n") {
				t.Fatalf("SKILL.md:\n%s", md)
			}
			if got.Frontmatter["name"] != "blog" || got.Frontmatter["description"] != `Say: "hi"` {
				t.Fatalf("front matter: %v", got.Frontmatter)
			}
			checkDigests(t, got)
			// what's served says the same on its own
			if again := one(t, newApp(t), mcpv1.Skill{Body: string(md)}); again.Description != got.Description || again.Files[0] != got.Files[0] {
				t.Fatalf("served SKILL.md reads as %+v", again)
			}
		})
	}
}

func TestSkillRefused(t *testing.T) {
	app := newApp(t)
	dir := func(files map[string]string) string { return write(t, t.TempDir(), files) }
	many := map[string]string{"SKILL.md": blogMD}
	for i := range mcpv1.MaxSkillFiles {
		many["f/"+strings.Repeat("x", i%50+1)+string(rune('a'+i%26))+string(rune('a'+i/26))] = ""
	}
	big := strings.Repeat("x", mcpv1.MaxSkillFileSize)
	file := filepath.Join(dir(map[string]string{"SKILL.md": blogMD}), "SKILL.md")
	for want, s := range map[string]mcpv1.Skill{
		"roles is empty":                 {Name: "x", Description: "x", Body: "x", Roles: []string{}},
		"roles holds an empty":           {Name: "x", Description: "x", Body: "x", Roles: []string{""}},
		"a path to its folder or a body": {Name: "x", Description: "x"},
		"(one of them)":                  {Path: "/tmp", Body: blogMD},
		"isn't absolute":                 {Path: "pb_hooks/skill"},
		"no such file":                   {Path: filepath.Join(t.TempDir(), "none")},
		"the skill's folder":             {Path: file},
		"has no SKILL.md":                {Path: dir(map[string]string{"README.md": "x"})},
		"needs a name":                   {Body: "# Blog"},
		"needs a description":            {Name: "blog", Body: "# Blog"},
		"single hyphens":                 {Name: "../blog", Description: "x", Body: "# Blog"},
		"lowercase":                      {Name: "Blog", Description: "x", Body: "# Blog"},
		"over 1024 characters":           {Name: "blog", Description: strings.Repeat("x", 1025), Body: "# Blog"},
		"front matter must be":           {Name: "blog", Description: "x", Body: "---\n- a\n---\n"},
		"isn't UTF-8":                    {Name: "blog", Description: "x", Body: "\xff"},
		"SKILL.md is over 256 KB":        {Name: "blog", Description: "x", Body: strings.Repeat("x", mcpv1.MaxSkillMDSize+1)},
		"over 512 files":                 {Path: dir(many)},
		"file big.txt is over 4096 KB":   {Path: dir(map[string]string{"SKILL.md": blogMD, "big.txt": big + "x"})},
		"over 16 MB":                     {Path: dir(map[string]string{"SKILL.md": blogMD, "1": big, "2": big, "3": big, "4": big})},
	} {
		err := mcpv1.AddSkill(app, s)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if n := len(mcpv1.Skills(app)); n != 0 {
		t.Errorf("%d refused skills are served", n)
	}
}

// On a host where apps share a process, a skill's folder is in the app's own folder.
func TestSkillPathOnSharedHost(t *testing.T) {
	app := newApp(t)
	extkit.SetAppID(app, "inst1")
	home, err := os.MkdirTemp(filepath.Dir(app.DataDir()), "skilltest_")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	own := write(t, filepath.Join(home, "own"), map[string]string{"SKILL.md": blogMD})
	if err := mcpv1.AddSkill(app, mcpv1.Skill{Path: own}); err != nil {
		t.Fatal(err)
	}

	// another app's folder: named directly, through .., and through a link in the app's own folder
	other, err := os.MkdirTemp(filepath.Dir(filepath.Dir(app.DataDir())), "otherapp_")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.RemoveAll(other) })
	write(t, other, map[string]string{"SKILL.md": blogMD})
	link := filepath.Join(home, "link")
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{other, home + "/../../" + filepath.Base(other), link} {
		if err := mcpv1.AddSkill(app, mcpv1.Skill{Path: p}); err == nil {
			t.Errorf("%s: a folder of another app was accepted", p)
		}
	}
	// an extension's compiled-in skill has no folder
	if err := mcpv1.AddSkill(app, mcpv1.Skill{FS: fstest.MapFS{"SKILL.md": {Data: []byte(blogMD)}}}); err != nil {
		t.Error(err)
	}
}

func TestSkillURIs(t *testing.T) {
	if got := mcpv1.SkillURI("blog", "assets/my logo#1.png"); got != "skill://blog/assets/my%20logo%231.png" {
		t.Fatal(got)
	}
	for uri, want := range map[string][2]string{
		"skill://blog":                          {"blog", ""},
		"skill://blog/SKILL.md":                 {"blog", "SKILL.md"},
		"skill://blog/assets/my%20logo%231.png": {"blog", "assets/my logo#1.png"},
	} {
		if skill, file, ok := mcpv1.ParseSkillURI(uri); !ok || skill != want[0] || file != want[1] {
			t.Errorf("%s: %q %q %v", uri, skill, file, ok)
		}
	}
	for _, uri := range []string{"", "skill://", "skill:///SKILL.md", "skill://blog/", "file:///etc/hosts", "skill://blog/%zz"} {
		if _, _, ok := mcpv1.ParseSkillURI(uri); ok {
			t.Errorf("%q parsed", uri)
		}
	}
}
