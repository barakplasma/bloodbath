// Package clicmdv1 is the cli.commands/v1 contract: the `pocketone` command tree. Each command path ("litestream
// restore") has at most one provider. It's the only way an extension adds commands, so an extension that's off has none:
//
//	clicmdv1.Contract.Provide(app, clicmdv1.Command{Path: "rehash", Short: "...", Run: ...})
//	clicmdv1.Provide(app, &cobra.Command{Use: "token", ...}) // a cobra command with its subcommands
//
// With the `link` command (ext/remotes) there is also a command for every operation of every wire contract linked into
// the binary ([Generated]); an extension replaces one by providing the same path. They run on the app in this folder,
// the remote __local__, or on the one --remote names ([Ctx.Remote]).
//
// [Mount] builds the tree once the app's contracts are sealed. Two extensions providing one path are a startup error
// until pocketone.yaml picks one (`providers: {cli.commands/v1: {rehash: rehasher}}`).
package clicmdv1

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"pocketone.dev/ext/extkit"
)

// Command is one `pocketone` command.
type Command struct {
	Path    string // the words after the binary's name: "litestream restore"
	Use     string // its arguments as help shows them ("<name> <url>"); "" for none
	Aliases []string
	Short   string
	Long    string
	Example string
	Hidden  bool                 // left out of help and the reference
	Args    cobra.PositionalArgs // nil: any
	Flags   func(fs *pflag.FlagSet)
	Run     func(c *Ctx, args []string) error // nil: a group, which only holds the commands under it

	// Remote commands call an app through [Ctx.Remote]: they take --remote, and don't open this folder's app unless they
	// need it. Serving ones also need that app to keep running.
	Remote, Serving bool

	// Destructive commands delete data or do something that can't be taken back: [Ctx.Remote] asks before one runs on a
	// linked app, unless --yes is given.
	Destructive bool

	raw    bool   // takes its arguments unparsed
	client bool   // a cobra command marked with [Client]
	source string // who answers it (CommandRef.Source); "" to tell from Run
}

// Contract is cli.commands/v1, keyed by command path.
var Contract = extkit.NewKeyedContract[Command]("cli.commands/v1", func(c Command) string { return c.Path })

// Provide provides each cobra command and the commands under it, one [Command] per path. Call it from an extension's
// Register. It keeps their names, aliases, help, arguments, flags (persistent ones too), Hidden and Run (or RunE). Other cobra
// fields, such as PreRun and PersistentPreRun, are ignored.
func Provide(app core.App, cmds ...*cobra.Command) {
	for _, c := range cmds {
		provide(app, "", c)
	}
}

func provide(app core.App, parent string, c *cobra.Command) {
	name, use, _ := strings.Cut(c.Use, " ")
	cmd := Command{Path: strings.TrimSpace(parent + " " + name), Use: use, Aliases: c.Aliases, Short: c.Short, Long: c.Long,
		Example: c.Example, Hidden: c.Hidden, Args: c.Args, Flags: func(fs *pflag.FlagSet) {
			fs.AddFlagSet(c.Flags())
			fs.AddFlagSet(c.PersistentFlags())
			fs.AddFlagSet(c.InheritedFlags())
		},
		Destructive: c.Annotations[annDestructive] != "", source: commandSource(c), client: IsClient(c), raw: c.DisableFlagParsing}
	if c.RunE != nil {
		cmd.Run = func(x *Ctx, args []string) error { return c.RunE(x.Cmd, args) }
	} else if c.Run != nil {
		cmd.Run = func(x *Ctx, args []string) error { c.Run(x.Cmd, args); return nil }
	}
	Contract.Provide(app, cmd)
	for _, sub := range c.Commands() {
		provide(app, cmd.Path, sub)
	}
}

// Ctx is a running command.
type Ctx struct {
	context.Context
	Cmd *cobra.Command
	Out io.Writer

	app         core.App
	serving     bool
	destructive bool
	stop        func() // stops the server this command started
}

// Flags are the command's flags.
func (c *Ctx) Flags() *pflag.FlagSet { return c.Cmd.Flags() }

// Caller calls contract id on the command's app ([Ctx.Remote]).
func (c *Ctx) Caller(id extkit.ContractID) (*extkit.Caller, error) {
	rc, err := c.Remote()
	if err != nil {
		return nil, err
	}
	return extkit.NewCaller(id, rc.Remote.URL, rc.Token, rc.HTTP), nil
}

// --- generated commands ----------------------------------------------------------------------------------------

// PathOf is the command path of a contract operation: the contract id's words (without a leading "remote"), then the
// operation, with the last id word dropped from its front: litestream/v1's restore is "litestream restore", remote/v1's
// status is "status", mail.suppression/v1's check is "mail suppression check".
func PathOf(id extkit.ContractID, op string) string {
	name, _, _ := strings.Cut(string(id), "/")
	words := strings.Split(name, ".")
	if words[0] == "remote" {
		words = words[1:]
	}
	if len(words) > 0 {
		last := words[len(words)-1]
		if op != last {
			op = strings.TrimPrefix(op, last+"_")
		}
		if op == last {
			op = ""
		}
	}
	parts := append([]string(nil), words...)
	if op != "" {
		parts = append(parts, strings.ReplaceAll(op, "_", "-"))
	}
	return strings.Join(parts, " ")
}

// Generated is a command for every operation people call of every wire contract linked into the binary: flags from
// its input's fields (and --json for the whole input), the answer printed as JSON. Public operations that take or
// return a raw body (an unsubscribe page, a mail provider's webhook) are for browsers and services, not people, and
// get none, like the ones marked `nocommand`.
func Generated() []Command {
	var out []Command
	for _, wi := range extkit.Wires() {
		for _, op := range wi.Ops {
			if op.Public && (op.RawIn || op.Out == extkit.OutRaw) || op.NoCommand {
				continue
			}
			out = append(out, generated(wi.ID, op))
		}
	}
	return out
}

func generated(id extkit.ContractID, op extkit.OpInfo) Command {
	fields := inputFields(op.In)
	return Command{
		source: "contract:" + string(id),
		Path:   PathOf(id, op.Name),
		Remote: true, Serving: op.Serving, Destructive: op.Destructive,
		Short: firstSentence(op.Desc) + " (" + string(id) + ")",
		Long:  op.Desc + "\n\nCalls " + op.Method + " /api/_c/" + string(id) + "/" + op.Path + " (" + scopeNote(op) + ").",
		Args:  cobra.NoArgs,
		Flags: func(fs *pflag.FlagSet) {
			for _, f := range fields {
				f.define(fs)
			}
			if op.In != nil {
				fs.String("json", "", "the whole input as JSON (@file reads a file, - reads stdin); flags override its fields")
			}
			if op.RawIn {
				fs.String("file", "-", "the body to send (- for stdin)")
				fs.String("content-type", "application/octet-stream", "the body's content type")
			}
			if op.Out == extkit.OutRaw {
				fs.StringP("output", "o", "", "the file to write (- for stdout); without it, the download's own name in this folder")
			}
		},
		Run: func(c *Ctx, _ []string) error {
			var in any
			if op.In != nil {
				v, err := buildInput(c.Flags(), op.In, fields)
				if err != nil {
					return err
				}
				in = v
			}
			caller, err := c.Caller(id)
			if err != nil {
				return err
			}
			return explain(id, callOp(c, caller, op, in))
		},
	}
}

func callOp(c *Ctx, caller *extkit.Caller, op extkit.OpInfo, in any) error {
	switch {
	case op.RawIn:
		path, _ := c.Flags().GetString("file")
		ct, _ := c.Flags().GetString("content-type")
		var r io.Reader = os.Stdin
		if path != "-" {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			r = f
		}
		var out json.RawMessage
		if err := caller.CallRawIn(c, op.Method, op.Path, extkit.RawIn{Body: r, ContentType: ct}, &out); err != nil {
			return err
		}
		return printJSON(c.Out, out)
	case op.Out == extkit.OutRaw:
		ro, err := caller.CallRawOut(c, op.Method, op.Path, in)
		if err != nil {
			return err
		}
		defer ro.Body.Close()
		output, _ := c.Flags().GetString("output")
		return save(c.Out, ro, output)
	case op.Out == extkit.OutStream:
		ctx, stop := signal.NotifyContext(c, os.Interrupt)
		defer stop()
		s, err := caller.CallStreamMethod(ctx, op.Method, op.Path, in)
		if err != nil {
			return err
		}
		defer s.Close()
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for {
			for _, e := range s.Poll() {
				b, _ := json.Marshal(e)
				fmt.Fprintln(c.Out, string(b))
			}
			select {
			case <-ctx.Done():
				return nil
			case <-s.Done:
				for _, e := range s.Poll() {
					b, _ := json.Marshal(e)
					fmt.Fprintln(c.Out, string(b))
				}
				if s.Err != nil {
					return s.Err()
				}
				return nil
			case <-tick.C:
			}
		}
	}
	var out json.RawMessage
	if err := caller.Call(c, op.Method, op.Path, in, &out); err != nil {
		return err
	}
	return printJSON(c.Out, out)
}

// save writes a download to output, or under its own name in the current folder. It never replaces a file by itself: the
// name is the server's. A file named with --output is replaced once the whole download is here.
func save(stdout io.Writer, ro extkit.RawOut, output string) error {
	if output == "-" || output == "" && ro.Name == "" {
		_, err := io.Copy(stdout, ro.Body)
		return err
	}
	part := output // what's written to
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	mode := fs.FileMode(0o644)
	if output == "" {
		if !safeName(ro.Name) {
			return fmt.Errorf("the download's name is %q; name the file to write with --output", ro.Name)
		}
		output, part = ro.Name, ro.Name
	} else if info, err := os.Stat(output); err == nil && !info.Mode().IsRegular() { // /dev/null, a pipe
		f, err := os.OpenFile(output, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, ro.Body)
		return errors.Join(err, f.Close())
	} else {
		if err == nil {
			if mode = info.Mode().Perm(); mode&0o200 == 0 {
				return fmt.Errorf("%s is read-only", output)
			}
			if output, err = filepath.EvalSymlinks(output); err != nil { // a link stays one
				return err
			}
		}
		part = fmt.Sprintf("%s.%d.part", output, os.Getpid())
	}
	f, err := os.OpenFile(part, flags, mode)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s is already here; name another file with --output", part)
	}
	if err != nil {
		return err
	}
	n, err := io.Copy(f, ro.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && part != output {
		err = os.Rename(part, output)
	}
	if err != nil {
		os.Remove(part)
		return fmt.Errorf("the download stopped: %w", err)
	}
	_, err = fmt.Fprintf(stdout, "%s (%d bytes)\n", output, n)
	return err
}

// safeName reports whether a server's name for a download may be used here: a plain name, that shows as what it is, and
// that no program reads as an option or as PocketOne's configuration.
func safeName(name string) bool {
	return filepath.IsLocal(name) && !strings.ContainsAny(name, `/\:`) && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "-") &&
		utf8.ValidString(name) && !strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }) &&
		!strings.HasPrefix(strings.ToLower(name), "pocketone.y")
}

// explain turns a contract error into a message for people.
func explain(id extkit.ContractID, err error) error {
	var ce *extkit.Error
	if !errors.As(err, &ce) {
		return err
	}
	if ce.Code == "http" && ce.Status == 404 {
		return fmt.Errorf("this app doesn't offer %s (`%s whoami` lists what it does)", id, extkit.Command)
	}
	return fmt.Errorf("%s (%s)", ce.Message, ce.Code)
}

func printJSON(w io.Writer, raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		_, err := w.Write(append(raw, '\n'))
		return err
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	_, err := fmt.Fprintln(w, string(b))
	return err
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i >= 0 {
		return s[:i]
	}
	return strings.TrimSuffix(s, ".")
}

// --- input flags -----------------------------------------------------------------------------------------------

type fieldKind int

const (
	kindString fieldKind = iota
	kindBool
	kindInt
	kindFloat
	kindTime
	kindStrings
	kindJSON // anything else: a JSON value
)

type field struct {
	json string // its name in the input
	flag string
	kind fieldKind
}

func inputFields(t reflect.Type) []field {
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	var out []field
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		name := strings.Split(sf.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = sf.Name
		}
		f := field{json: name, flag: strings.ReplaceAll(strings.ToLower(name), "_", "-"), kind: kindJSON}
		switch {
		case sf.Type == reflect.TypeOf(time.Time{}):
			f.kind = kindTime
		case sf.Type == reflect.TypeOf(json.RawMessage{}):
			f.kind = kindJSON
		case sf.Type.Kind() == reflect.String:
			f.kind = kindString
		case sf.Type.Kind() == reflect.Bool:
			f.kind = kindBool
		case sf.Type.Kind() >= reflect.Int && sf.Type.Kind() <= reflect.Uint64:
			f.kind = kindInt
		case sf.Type.Kind() == reflect.Float32 || sf.Type.Kind() == reflect.Float64:
			f.kind = kindFloat
		case sf.Type.Kind() == reflect.Slice && sf.Type.Elem().Kind() == reflect.String:
			f.kind = kindStrings
		}
		out = append(out, f)
	}
	return out
}

func (f field) define(fs *pflag.FlagSet) {
	switch f.kind {
	case kindBool:
		fs.Bool(f.flag, false, "")
	case kindInt:
		fs.Int64(f.flag, 0, "")
	case kindFloat:
		fs.Float64(f.flag, 0, "")
	case kindStrings:
		fs.StringSlice(f.flag, nil, "")
	case kindTime:
		fs.String(f.flag, "", `a time: RFC 3339 ("2026-11-10T15:00:00Z"), local ("2026-11-10 15:00"), or relative to now ("-2h")`)
	case kindJSON:
		fs.String(f.flag, "", "a JSON value (@file reads a file)")
	default:
		fs.String(f.flag, "", "")
	}
}

// buildInput makes the operation's input from --json and the flags given.
func buildInput(fs *pflag.FlagSet, t reflect.Type, fields []field) (any, error) {
	m := map[string]any{}
	if raw, _ := fs.GetString("json"); raw != "" {
		b, err := readArg(raw)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("--json: %w", err)
		}
	}
	for _, f := range fields {
		if !fs.Changed(f.flag) {
			continue
		}
		switch f.kind {
		case kindBool:
			m[f.json], _ = fs.GetBool(f.flag)
		case kindInt:
			m[f.json], _ = fs.GetInt64(f.flag)
		case kindFloat:
			m[f.json], _ = fs.GetFloat64(f.flag)
		case kindStrings:
			m[f.json], _ = fs.GetStringSlice(f.flag)
		case kindTime:
			s, _ := fs.GetString(f.flag)
			at, err := ParseTime(s)
			if err != nil {
				return nil, fmt.Errorf("--%s: %w", f.flag, err)
			}
			m[f.json] = at.UTC().Format(time.RFC3339Nano)
		case kindJSON:
			s, _ := fs.GetString(f.flag)
			b, err := readArg(s)
			if err != nil {
				return nil, err
			}
			var v any
			if err := json.Unmarshal(b, &v); err != nil {
				return nil, fmt.Errorf("--%s: not JSON: %w", f.flag, err)
			}
			m[f.json] = v
		default:
			m[f.json], _ = fs.GetString(f.flag)
		}
	}
	b, _ := json.Marshal(m)
	v := reflect.New(t)
	if err := json.Unmarshal(b, v.Interface()); err != nil {
		return nil, err
	}
	return v.Elem().Interface(), nil
}

func readArg(s string) ([]byte, error) {
	switch {
	case s == "-":
		return io.ReadAll(os.Stdin)
	case strings.HasPrefix(s, "@"):
		return os.ReadFile(s[1:])
	}
	return []byte(s), nil
}

func ParseTime(s string) (time.Time, error) {
	if d, err := time.ParseDuration(s); err == nil {
		return time.Now().Add(d), nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02"} {
		if layout == time.RFC3339Nano {
			if t, err := time.Parse(layout, s); err == nil {
				return t, nil
			}
			continue
		}
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("can't read %q as a time", s)
}

// --- the tree --------------------------------------------------------------------------------------------------

// Mount adds app's commands to root: every provided cli.commands/v1 command (replacing a command already at its
// path), then, when something provides the `link` command, the generated ones nothing provides. Call it once app's
// contracts are sealed (after extkit.Setup; the standard set's Register does it).
func Mount(app core.App, root *cobra.Command) {
	provided := map[string]Command{}
	for _, c := range Contract.All(app) {
		provided[c.Path] = c
	}
	var paths []string
	for p := range provided {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	// a group made for a contract's commands names the contract
	groups := map[string]string{}
	for _, wi := range extkit.Wires() {
		if p := PathOf(wi.ID, ""); p != "" {
			groups[p] = "Calls " + string(wi.ID)
		}
	}
	for _, p := range paths {
		attach(app, root, provided[p], true, groups)
	}
	if _, ok := provided["link"]; ok {
		for _, g := range Generated() {
			if _, ok := provided[g.Path]; !ok {
				attach(app, root, g, false, groups)
			}
		}
	}
	root.AddCommand(referenceCommand(app, root))
}

func attach(app core.App, root *cobra.Command, c Command, replace bool, groups map[string]string) {
	words := strings.Fields(c.Path)
	if len(words) == 0 {
		return
	}
	parent := root
	for i, w := range words[:len(words)-1] {
		next := child(parent, w)
		if next == nil {
			short := groups[strings.Join(words[:i+1], " ")]
			if short == "" {
				short = "Commands under " + strings.Join(words[:i+1], " ")
			}
			next = &cobra.Command{Use: w, Short: short}
			parent.AddCommand(next)
		}
		parent = next
	}
	leaf := words[len(words)-1]
	var under []*cobra.Command // the commands already under it
	if old := child(parent, leaf); old != nil {
		if !replace {
			return // a hand-written command already answers here
		}
		parent.RemoveCommand(old)
		under = old.Commands()
		old.RemoveCommand(under...)
	}
	use := leaf
	if c.Use != "" {
		use += " " + c.Use
	}
	cmd := &cobra.Command{Use: use, Aliases: c.Aliases, Short: c.Short, Long: c.Long, Example: c.Example, Hidden: c.Hidden, Args: c.Args, SilenceUsage: true, DisableFlagParsing: c.raw}
	cmd.AddCommand(under...)
	if c.Flags != nil {
		c.Flags(cmd.Flags())
	}
	parent.AddCommand(cmd)
	run := c.Run
	if run == nil {
		return
	}
	source := c.source
	if source == "" {
		source = sourceOf(run)
	}
	cmd.Annotations = map[string]string{annSource: source}
	cmd.RunE = func(cc *cobra.Command, args []string) error {
		ctx := cc.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		x := &Ctx{Context: ctx, Cmd: cc, Out: cc.OutOrStdout(), app: app, serving: c.Serving, destructive: c.Destructive}
		if !c.Remote && !c.client {
			return run(x, args)
		}
		return x.run(run, args)
	}
	if c.Remote {
		RemoteFlag(cmd)
	}
	if c.Destructive {
		yesFlag(cmd)
	}
	if c.Remote || c.client {
		Client(cmd)
	}
	if f := cmd.Flags().Lookup("remote"); f != nil && f.NoOptDefVal == defaultRemote {
		check := cmd.Args
		cmd.Args = func(cc *cobra.Command, args []string) error {
			if err := strayRemote(cc, args); err != nil || check == nil {
				return err
			}
			return check(cc, args)
		}
	}
}

func child(parent *cobra.Command, name string) *cobra.Command {
	for _, c := range parent.Commands() {
		if c.Name() == name || c.HasAlias(name) {
			return c
		}
	}
	return nil
}

// scopeNote says who may call op and the token scope it needs, for a command's help.
func scopeNote(op extkit.OpInfo) string {
	note := "token scope: " + op.Scope
	switch {
	case op.Public:
		return "anyone may call it (proof: " + op.Proof + ")"
	case op.Read:
		note += " or " + op.Scope + extkit.ReadSuffix
	}
	if op.Owner != "" || op.Owned != "" {
		note += "; acts on one owner's data: another owner's needs " + op.Scope + extkit.AllSuffix
	}
	return note
}
