package mcpv1

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"gopkg.in/yaml.v3"
	"pocketone.dev/ext/extkit"
)

// SkillsExtension is the id of MCP's Skills extension
// (https://modelcontextprotocol.io/extensions/skills/overview), which a server and a client declare in their
// capabilities.
const SkillsExtension = "io.modelcontextprotocol/skills"

// SkillFileName is the file every skill has at its root.
const SkillFileName = "SKILL.md"

// Limits of one skill. The file count and the total are the Skills extension's own: a client doesn't have to load a
// larger skill. A skill over a limit is refused whole, never served in part.
const (
	MaxSkillFiles    = 512
	MaxSkillSize     = 16 << 20
	MaxSkillFileSize = 4 << 20
	// MaxSkillMDSize caps SKILL.md, which an agent reads whole.
	MaxSkillMDSize = 256 << 10
	// maxSkillEntries caps how many files and folders are looked at, skipped ones included.
	maxSkillEntries = 4096
)

// Skill is an Agent Skill (https://agentskills.io/specification) the app hands to the agents connected to its MCP
// server: a SKILL.md with instructions, and the files it refers to. Give exactly one of Path, FS and Body.
type Skill struct {
	// Name: up to 64 lowercase letters, digits and single hyphens, unique per app. Default: SKILL.md's front matter.
	Name string
	// Description says what the skill does and when to use it, in up to 1024 characters. Default: SKILL.md's front
	// matter. When Name or Description differs from the front matter, SKILL.md is served with these values in it.
	Description string

	// Path is the absolute path of a folder holding SKILL.md. Its files are read again when they change. Hidden files,
	// symbolic links and anything else that isn't a regular file are left out. When the app shares its process with
	// others ([extkit.AppID]), the folder must be inside the app's own folder.
	Path string
	// FS holds SKILL.md at its root: for a skill compiled into the binary (an embed.FS, through fs.Sub).
	FS fs.FS
	// Body is the text of SKILL.md, for a skill of one file.
	Body string

	// Roles lists the roles that get the skill, as on [Tool]: every auth collection is a role of the same name. To
	// other callers the skill doesn't exist, in any method. Nil: everyone who can connect, and its name and
	// description are public (in /llms.txt). An empty list that isn't nil is refused.
	Roles []string
}

// SkillFile is one file of a skill.
type SkillFile struct {
	// Path in the skill's folder, with slashes: "SKILL.md", "references/fields.md".
	Path string
	// Digest is "sha256:" and the hex SHA-256 of the bytes served.
	Digest string
	// Size of the bytes served.
	Size     int64
	MIMEType string
	// Text: the file is UTF-8 text (else it's sent as base64).
	Text bool
}

// ServedSkill is a skill as it is now: its front matter and every file with its digest.
type ServedSkill struct {
	Name        string
	Description string
	Roles       []string
	// Frontmatter is all of SKILL.md's front matter.
	Frontmatter map[string]any
	// Files are all of its files, SKILL.md first, the rest by path.
	Files []SkillFile

	src *skillSource
	md  []byte // SKILL.md as served
}

// SkillURI is the resource URI of a file of a skill ("" for the skill's folder).
func SkillURI(skill, file string) string {
	uri := "skill://" + skill
	if file == "" {
		return uri
	}
	for _, seg := range strings.Split(file, "/") {
		uri += "/" + url.PathEscape(seg)
	}
	return uri
}

// ParseSkillURI splits a skill:// URI into the skill's name and the path in its folder ("" for the folder itself).
// The path is only good for looking up in [ServedSkill.Files], never for opening a file.
func ParseSkillURI(uri string) (skill, file string, ok bool) {
	rest, ok := strings.CutPrefix(uri, "skill://")
	if !ok {
		return "", "", false
	}
	skill, file, sub := strings.Cut(rest, "/")
	if skill == "" || sub && file == "" {
		return "", "", false
	}
	file, err := url.PathUnescape(file)
	if err != nil {
		return "", "", false
	}
	return skill, file, true
}

// File finds one of the skill's files by its path.
func (s *ServedSkill) File(p string) (SkillFile, bool) {
	for _, f := range s.Files {
		if f.Path == p {
			return f, true
		}
	}
	return SkillFile{}, false
}

// Read reads one of the skill's Files as it is now, and describes the bytes it returns: when the file changed since the
// skill was listed, the digest, size and type are the new ones. Any other path is [fs.ErrNotExist].
func (s *ServedSkill) Read(p string) (SkillFile, []byte, error) {
	f, ok := s.File(p)
	if !ok {
		return SkillFile{}, nil, fs.ErrNotExist
	}
	if p == SkillFileName {
		return f, s.md, nil
	}
	fsys, done, err := s.src.open()
	if err != nil {
		return SkillFile{}, nil, err
	}
	defer done()
	data, err := readSkillFile(fsys, p, MaxSkillFileSize)
	if err != nil {
		return SkillFile{}, nil, err
	}
	return skillFile(p, data), data, nil
}

var errEmptyRoles = errors.New("roles is empty: name the auth collections that get the skill, or leave roles out to " +
	"give it to everyone")

// AddSkill adds a skill to app's MCP server (call it in Register). It reads the skill and returns what is wrong with
// it, if anything. A second skill with the same name replaces the first.
func AddSkill(app core.App, s Skill) error {
	given := 0
	for _, set := range []bool{s.Path != "", s.FS != nil, s.Body != ""} {
		if set {
			given++
		}
	}
	if given != 1 {
		return errors.New("a skill needs a path to its folder or a body (one of them)")
	}
	if s.Roles != nil && len(s.Roles) == 0 {
		return errEmptyRoles
	}
	if slices.Contains(s.Roles, "") {
		return errors.New("roles holds an empty name")
	}
	src := &skillSource{app: app, skill: s}
	if s.Path != "" && !filepath.IsAbs(s.Path) {
		return fmt.Errorf("the skill's path %q isn't absolute (in pb_hooks, start it with ${__hooks}/)", s.Path)
	}
	loaded, err := src.load()
	if err != nil {
		return err
	}
	src.skill.Name = loaded.Name // the name it's known by from here on
	r := registryOf(app)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.skills == nil {
		r.skills = map[string]*skillSource{}
	}
	r.skills[loaded.Name] = src
	return nil
}

// Skills are the skills every provider serves on app, by name, as their files are now. The provider serves each only
// to callers holding one of its Roles. One that can't be read any more is left out and logged.
func Skills(app core.App) []*ServedSkill {
	r := registryOf(app)
	r.mu.Lock()
	srcs := make([]*skillSource, 0, len(r.skills))
	for _, src := range r.skills {
		srcs = append(srcs, src)
	}
	r.mu.Unlock()
	out := make([]*ServedSkill, 0, len(srcs))
	for _, src := range srcs {
		s, err := src.load()
		if err != nil {
			src.report(err)
			continue
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// skillSource is a registered skill: where its files are.
type skillSource struct {
	app   core.App
	skill Skill

	mu       sync.Mutex
	body     *ServedSkill // the skill made of skill.Body, which can't change
	reported string
}

func (src *skillSource) report(err error) {
	src.mu.Lock()
	fresh := src.reported != err.Error()
	src.reported = err.Error()
	src.mu.Unlock()
	if fresh {
		src.app.Logger().Error("mcp: a skill is unavailable", "skill", src.skill.Name, "error", err.Error())
	}
}

// open returns the skill's files. A folder is opened as an [os.Root], so nothing read through it leaves the folder.
func (src *skillSource) open() (fs.FS, func(), error) {
	if src.skill.FS != nil {
		return src.skill.FS, func() {}, nil
	}
	root, err := src.openRoot()
	if err != nil {
		return nil, nil, fmt.Errorf("the skill's folder: %w", err)
	}
	return root.FS(), func() { root.Close() }, nil
}

func (src *skillSource) openRoot() (*os.Root, error) {
	p := filepath.Clean(src.skill.Path)
	if extkit.AppID(src.app) == "" { // the app has the process to itself: its hooks may read any folder anyway
		return os.OpenRoot(p)
	}
	dir, err := filepath.Abs(filepath.Dir(src.app.DataDir()))
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, errors.New("it must be inside the app's folder")
	}
	app, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer app.Close()
	return app.OpenRoot(rel) // refuses links that lead out of the app's folder
}

// load reads the skill. A folder is read whole every time: a size and a modification time don't tell whether a file
// changed (an unpacked archive or a copy can keep both), and clients check the digests.
func (src *skillSource) load() (*ServedSkill, error) {
	src.mu.Lock()
	defer src.mu.Unlock()
	if src.skill.Body != "" {
		if src.body == nil {
			s, err := src.served([]byte(src.skill.Body))
			if err != nil {
				return nil, err
			}
			src.body = s
		}
		return src.body, nil
	}
	fsys, done, err := src.open()
	if err != nil {
		return nil, err
	}
	defer done()
	paths, err := listSkillFiles(fsys)
	if err != nil {
		return nil, err
	}
	raw, err := readSkillFile(fsys, SkillFileName, MaxSkillMDSize)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("the skill's folder has no " + SkillFileName)
	}
	if err != nil {
		return nil, err
	}
	s, err := src.served(raw)
	if err != nil {
		return nil, err
	}
	total := s.Files[0].Size
	for _, p := range paths {
		if p == SkillFileName {
			continue
		}
		data, err := readSkillFile(fsys, p, MaxSkillFileSize)
		if errors.Is(err, fs.ErrNotExist) { // gone since it was listed
			continue
		}
		if err != nil {
			return nil, err
		}
		s.Files = append(s.Files, skillFile(p, data))
		total += int64(len(data))
	}
	if total > MaxSkillSize {
		return nil, errTooLarge
	}
	sort.Slice(s.Files, func(i, j int) bool {
		if a, b := s.Files[i].Path == SkillFileName, s.Files[j].Path == SkillFileName; a != b {
			return a
		}
		return s.Files[i].Path < s.Files[j].Path
	})
	src.reported = ""
	return s, nil
}

var errTooLarge = fmt.Errorf("the skill is over %d MB", MaxSkillSize>>20)

// listSkillFiles walks a skill's folder. What it doesn't list can't be read by anyone.
func listSkillFiles(fsys fs.FS) ([]string, error) {
	var files []string
	entries, total := 0, int64(0)
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if entries++; entries > maxSkillEntries {
			return fmt.Errorf("the skill's folder holds over %d files and folders", maxSkillEntries)
		}
		if strings.HasPrefix(d.Name(), ".") || !utf8.ValidString(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() { // a folder, a symbolic link, a device ...
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if len(files) >= MaxSkillFiles {
			return fmt.Errorf("the skill has over %d files", MaxSkillFiles)
		}
		if total += info.Size(); total > MaxSkillSize {
			return errTooLarge
		}
		files = append(files, p)
		return nil
	})
	return files, err
}

// readSkillFile reads a listed file. One that is no longer a regular file in regular folders is [fs.ErrNotExist]: opening
// a path follows symbolic links, and one put there since may lead to a hidden file.
func readSkillFile(fsys fs.FS, p string, max int64) ([]byte, error) {
	f, err := fsys.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	at, err := fs.Lstat(fsys, p)
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !at.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	// files on disk have an identity; compiled-in ones don't, and can't change
	if onDisk := os.SameFile(opened, opened); onDisk && !os.SameFile(opened, at) {
		return nil, fs.ErrNotExist
	}
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		if info, err := fs.Lstat(fsys, dir); err != nil {
			return nil, err
		} else if !info.IsDir() {
			return nil, fs.ErrNotExist
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("the skill's file %s is over %d KB", p, max>>10)
	}
	return data, nil
}

func skillFile(p string, data []byte) SkillFile {
	sum := sha256.Sum256(data)
	f := SkillFile{Path: p, Digest: "sha256:" + hex.EncodeToString(sum[:]), Size: int64(len(data)), Text: utf8.Valid(data)}
	f.MIMEType = skillTypes[strings.ToLower(path.Ext(p))]
	switch {
	case f.MIMEType != "":
	case f.Text:
		f.MIMEType = "text/plain"
	default:
		f.MIMEType = "application/octet-stream"
	}
	return f
}

// skillTypes are the media types of files skills hold. The system's own table differs by machine.
var skillTypes = map[string]string{
	".md": "text/markdown", ".txt": "text/plain", ".html": "text/html", ".css": "text/css", ".csv": "text/csv",
	".json": "application/json", ".yaml": "application/yaml", ".yml": "application/yaml", ".xml": "application/xml",
	".js": "text/javascript", ".mjs": "text/javascript", ".ts": "text/typescript", ".py": "text/x-python",
	".sh": "text/x-shellscript", ".pdf": "application/pdf", ".svg": "image/svg+xml", ".png": "image/png",
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
}

var skillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// served checks SKILL.md and returns the skill with that one file. SKILL.md is served as written, unless its front
// matter lacks the declared name or description or says something else: then it's written again with them in it, since
// clients refuse a skill whose listing and file differ.
func (src *skillSource) served(raw []byte) (*ServedSkill, error) {
	if len(raw) > MaxSkillMDSize {
		return nil, fmt.Errorf("the skill's %s is over %d KB", SkillFileName, MaxSkillMDSize>>10)
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("the skill's " + SkillFileName + " isn't UTF-8 text")
	}
	front, body, has := splitFrontmatter(string(raw))
	var doc yaml.Node
	if has {
		if err := yaml.Unmarshal([]byte(front), &doc); err != nil {
			return nil, fmt.Errorf("the skill's front matter: %w", err)
		}
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, errors.New("the skill's front matter must be a list of `key: value` lines")
	}
	plainDates(&doc)

	changed := setKey(top, "name", src.skill.Name)
	changed = setKey(top, "description", src.skill.Description) || changed
	if changed {
		out, err := yaml.Marshal(&doc)
		if err != nil {
			return nil, fmt.Errorf("the skill's front matter: %w", err)
		}
		raw = []byte("---\n" + string(out) + "---\n" + body)
	}

	fm := map[string]any{}
	if err := top.Decode(&fm); err != nil {
		return nil, fmt.Errorf("the skill's front matter: %w", err)
	}
	if _, err := json.Marshal(fm); err != nil {
		return nil, fmt.Errorf("the skill's front matter can't be written as JSON: %w", err)
	}
	name, _ := fm["name"].(string)
	desc, _ := fm["description"].(string)
	switch {
	case name == "":
		return nil, errors.New("the skill needs a name, in the call or in " + SkillFileName + "'s front matter")
	case len(name) > 64 || !skillName.MatchString(name):
		return nil, fmt.Errorf("the skill's name %q must be up to 64 lowercase letters, digits and single hyphens", name)
	case strings.TrimSpace(desc) == "":
		return nil, fmt.Errorf("the skill %s needs a description, in the call or in %s's front matter", name, SkillFileName)
	case utf8.RuneCountInString(desc) > 1024:
		return nil, fmt.Errorf("the skill %s's description is over 1024 characters", name)
	}
	return &ServedSkill{Name: name, Description: desc, Roles: src.skill.Roles, Frontmatter: fm,
		Files: []SkillFile{skillFile(SkillFileName, raw)}, src: src, md: raw}, nil
}

// splitFrontmatter cuts the YAML between a first line `---` and the next one off a Markdown file.
func splitFrontmatter(s string) (front, body string, ok bool) {
	first, rest, found := strings.Cut(s, "\n")
	if !found || strings.TrimRight(first, " \t\r") != "---" {
		return "", s, false
	}
	for at := 0; at < len(rest); {
		line, _, more := strings.Cut(rest[at:], "\n")
		next := at + len(line)
		if more {
			next++
		}
		if strings.TrimRight(line, " \t\r") == "---" {
			return rest[:at], rest[next:], true
		}
		at = next
	}
	return "", s, false
}

// plainDates makes unquoted dates strings, as they are written: JSON has no date, and clients compare the front matter
// field by field.
func plainDates(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!timestamp" {
		n.Tag = "!!str"
	}
	for _, c := range n.Content {
		plainDates(c)
	}
}

// setKey sets key to value in a YAML mapping (no value: leaves it) and reports whether that changed it.
func setKey(m *yaml.Node, key, value string) bool {
	if value == "" {
		return false
	}
	node := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			if old := m.Content[i+1]; old.Kind == yaml.ScalarNode && old.ShortTag() == "!!str" && old.Value == value {
				return false
			}
			m.Content[i+1] = node
			return true
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, node)
	return true
}
