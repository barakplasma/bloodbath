package mcp

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	mcpv1 "pocketone.dev/ext/contracts/mcp/v1"
)

// The app's Agent Skills (mcpv1.AddSkill, $mcp.addSkill) reach an agent in three ways:
//   - MCP's Skills extension (skills/list, skills/get, resources/directory/read), on protocol versions from 2026-07-28;
//   - resources (resources/list, resources/read), on every version;
//   - the read-only tool mcp_read_skill, for clients that didn't declare the extension.
//
// All of them start from skillsFor, so a caller finds only the skills for its role, and a file is only ever looked up
// in the skill's list of files.

// ReadSkillTool is the tool that reads a skill for clients without the Skills extension.
const ReadSkillTool = "mcp_read_skill"

// codeResourceNotFound is what protocol versions before 2026-07-28 answer for an unknown resource; later ones use
// codeInvalidParams.
const codeResourceNotFound = -32002

// dirType marks a folder among resources.
const dirType = "inode/directory"

// skillsFor are the skills the caller gets. A connection limited to scopes gets the same ones: a skill is text about
// the app, and what it describes is still checked against the scopes.
func (s *Server) skillsFor(g *Grant) []*mcpv1.ServedSkill {
	out := []*mcpv1.ServedSkill{}
	for _, sk := range mcpv1.Skills(s.app) {
		if roleSees(g, false, sk.Roles) {
			out = append(out, sk)
		}
	}
	return out
}

func findSkill(skills []*mcpv1.ServedSkill, name string) *mcpv1.ServedSkill {
	for _, sk := range skills {
		if sk.Name == name {
			return sk
		}
	}
	return nil
}

// skillMethod answers the resources and skills methods; ok is false for any other method.
func (s *Server) skillMethod(e *core.RequestEvent, g *Grant, p protocol, msg *rpcRequest) (ok bool, err error) {
	switch msg.Method {
	case "resources/list", "resources/templates/list", "resources/read":
	case "skills/list", "skills/get", "resources/directory/read":
		if !p.stateless { // the extension is defined from 2026-07-28 on
			return false, nil
		}
	default:
		return false, nil
	}
	var in struct {
		URI    string `json:"uri"`
		Cursor string `json:"cursor"`
	}
	if len(msg.Params) > 0 {
		if err := json.Unmarshal(msg.Params, &in); err != nil {
			return true, e.JSON(http.StatusOK, rpcError(msg.ID, codeInvalidParams, "Invalid params: "+err.Error()))
		}
	}
	if in.Cursor != "" { // every list is one page, so no cursor was ever handed out
		return true, e.JSON(http.StatusOK, rpcError(msg.ID, codeInvalidParams, "Invalid cursor."))
	}
	skills := s.skillsFor(g)
	reply := func(res map[string]any, ttlMs int) error {
		return e.JSON(http.StatusOK, rpcResult(msg.ID, s.cacheable(e, p, res, ttlMs)))
	}
	// An unknown skill, a file it doesn't have and a skill for another role all get this answer.
	notFound := func(code int, message string) error {
		res := rpcError(msg.ID, code, message)
		res["error"].(map[string]any)["data"] = map[string]any{"uri": in.URI}
		return e.JSON(http.StatusOK, res)
	}

	switch msg.Method {
	case "resources/templates/list":
		return true, reply(map[string]any{"resourceTemplates": []any{}}, listTTL)

	case "resources/list":
		list := []map[string]any{}
		for _, sk := range skills {
			for _, f := range sk.Files {
				list = append(list, skillResource(sk, f))
			}
		}
		return true, reply(map[string]any{"resources": list}, listTTL)

	case "resources/read":
		code := codeInvalidParams
		if !p.stateless {
			code = codeResourceNotFound
		}
		name, file, _ := mcpv1.ParseSkillURI(in.URI)
		sk := findSkill(skills, name)
		if sk == nil {
			return true, notFound(code, "Resource not found")
		}
		f, found := sk.File(file)
		if !found {
			return true, notFound(code, "Resource not found")
		}
		data, err := s.readSkill(sk, file)
		if errors.Is(err, fs.ErrNotExist) {
			return true, notFound(code, "Resource not found")
		}
		if err != nil {
			return true, e.JSON(http.StatusOK, rpcError(msg.ID, codeInternal, errSkillRead.Error()))
		}
		// never fresh: a client that refreshed the skill's digests must get the bytes they belong to
		return true, reply(map[string]any{"contents": []any{resourceContents(sk, f, data)}}, 0)

	case "skills/list":
		list := []map[string]any{}
		for _, sk := range skills {
			list = append(list, skillEntry(sk))
		}
		return true, reply(map[string]any{"skills": list}, listTTL)

	case "skills/get":
		name, file, _ := mcpv1.ParseSkillURI(in.URI)
		sk := findSkill(skills, name)
		if sk == nil || file != mcpv1.SkillFileName {
			return true, notFound(codeInvalidParams, "Unknown skill")
		}
		return true, reply(map[string]any{"skill": skillEntry(sk)}, 0)

	default: // resources/directory/read
		name, dir, parsed := mcpv1.ParseSkillURI(in.URI)
		if sk := findSkill(skills, name); parsed && sk != nil {
			if list := skillFolder(sk, dir); list != nil {
				return true, reply(map[string]any{"resources": list}, listTTL)
			}
		}
		return true, notFound(codeInvalidParams, "Not a directory resource")
	}
}

var errSkillRead = errors.New("the skill's file couldn't be read")

// readSkill reads a file of a skill; what went wrong with the disk is for the app's log, not for the caller.
func (s *Server) readSkill(sk *mcpv1.ServedSkill, file string) ([]byte, error) {
	data, err := sk.Read(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		s.app.Logger().Error("mcp: "+errSkillRead.Error(), "skill", sk.Name, "file", file, "error", err.Error())
	}
	return data, err
}

// skillEntry is a skill as skills/list and skills/get describe it.
func skillEntry(sk *mcpv1.ServedSkill) map[string]any {
	files := make([]map[string]any, 0, len(sk.Files))
	for _, f := range sk.Files {
		files = append(files, map[string]any{"uri": mcpv1.SkillURI(sk.Name, f.Path), "digest": f.Digest, "size": f.Size})
	}
	return map[string]any{"uri": mcpv1.SkillURI(sk.Name, mcpv1.SkillFileName), "frontmatter": sk.Frontmatter, "resources": files}
}

// skillResource is a skill's file as resources/list describes it.
func skillResource(sk *mcpv1.ServedSkill, f mcpv1.SkillFile) map[string]any {
	res := map[string]any{"uri": mcpv1.SkillURI(sk.Name, f.Path), "name": path.Base(f.Path), "mimeType": f.MIMEType, "size": f.Size}
	if f.Path == mcpv1.SkillFileName {
		res["name"], res["description"] = sk.Name, sk.Description
	}
	return res
}

// skillFolder are the files and folders directly in a folder of a skill ("" for its root), nil when it has no such
// folder.
func skillFolder(sk *mcpv1.ServedSkill, dir string) []map[string]any {
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	var out []map[string]any
	seen := map[string]bool{}
	for _, f := range sk.Files {
		rest, in := strings.CutPrefix(f.Path, prefix)
		if !in {
			continue
		}
		sub, _, deeper := strings.Cut(rest, "/")
		if !deeper {
			out = append(out, skillResource(sk, f))
		} else if !seen[sub] {
			seen[sub] = true
			out = append(out, map[string]any{"uri": mcpv1.SkillURI(sk.Name, prefix+sub), "name": sub, "mimeType": dirType})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i]["uri"].(string) < out[j]["uri"].(string) })
	return out
}

func resourceContents(sk *mcpv1.ServedSkill, f mcpv1.SkillFile, data []byte) map[string]any {
	c := map[string]any{"uri": mcpv1.SkillURI(sk.Name, f.Path), "mimeType": f.MIMEType}
	if f.Text {
		c["text"] = string(data)
	} else {
		c["blob"] = base64.StdEncoding.EncodeToString(data)
	}
	return c
}

// skillsText names the caller's skills in the instructions, for a client that didn't declare the extension.
func skillsText(skills []*mcpv1.ServedSkill) string {
	var b strings.Builder
	b.WriteString("This app has skills: instructions for getting things done here. Before a task one of them covers, read it " +
		"with the " + ReadSkillTool + " tool.")
	for _, sk := range skills {
		b.WriteString("\n- " + skillLine(sk))
	}
	return b.String()
}

// skillLine is a skill on one line, whatever its description holds.
func skillLine(sk *mcpv1.ServedSkill) string {
	return sk.Name + ": " + strings.Join(strings.Fields(sk.Description), " ")
}

// readSkillTool is mcp_read_skill as tools/list describes it to a caller with these skills.
func readSkillTool(skills []*mcpv1.ServedSkill) map[string]any {
	names := []any{}
	for _, sk := range skills {
		names = append(names, sk.Name)
	}
	return map[string]any{
		"name":  ReadSkillTool,
		"title": "Read a skill",
		"description": "Reads one of this app's skills: instructions for getting things done here. Read the one that covers " +
			"your task before you start. Without arguments it lists them.",
		"inputSchema": obj(props{
			"skill": map[string]any{"type": "string", "enum": names, "description": "The skill's name."},
			"file":  str("A file of the skill, by its path (such as references/fields.md). Default: " + mcpv1.SkillFileName + "."),
		}),
		"annotations": Read,
	}
}

// runReadSkill answers a call of mcp_read_skill.
func (s *Server) runReadSkill(skills []*mcpv1.ServedSkill, args map[string]any) map[string]any {
	name, file := argStr(args, "skill"), argStr(args, "file")
	if name == "" {
		lines := []string{}
		for _, sk := range skills {
			lines = append(lines, "- "+skillLine(sk))
		}
		return textResult("Skills of this app:\n"+strings.Join(lines, "\n"), false)
	}
	sk := findSkill(skills, name)
	if sk == nil {
		return errorResult(fmt.Errorf("no skill %q; call %s without arguments for the list", name, ReadSkillTool))
	}
	if file == "" {
		file = mcpv1.SkillFileName
	}
	file = path.Clean(file) // ./references/fields.md; what doesn't name one of its files is refused below
	f, ok := sk.File(file)
	if !ok {
		return errorResult(fmt.Errorf("the skill %s has no file %q", name, file))
	}
	data, err := s.readSkill(sk, file)
	if err != nil {
		return errorResult(errSkillRead)
	}
	content := Content{}
	switch {
	case f.Text:
		text := string(data)
		if max := s.cfg.MaxResponse; len(text) > max {
			text = strings.ToValidUTF8(text[:max], "") + fmt.Sprintf("\n\n[cut at %d KB]", max>>10)
		}
		content = append(content, map[string]any{"type": "text", "text": text})
	case strings.HasPrefix(f.MIMEType, "image/"):
		content = append(content, map[string]any{"type": "image", "mimeType": f.MIMEType, "data": base64.StdEncoding.EncodeToString(data)})
	default:
		content = append(content, map[string]any{"type": "resource", "resource": resourceContents(sk, f, data)})
	}
	if file == mcpv1.SkillFileName && len(sk.Files) > 1 {
		paths := []string{}
		for _, f := range sk.Files[1:] {
			paths = append(paths, "- "+f.Path)
		}
		content = append(content, map[string]any{"type": "text", "text": "This skill's other files (pass one as file):\n" + strings.Join(paths, "\n")})
	}
	return toolResult(content)
}
