package remotes

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	clicmdv1 "pocketone.dev/ext/contracts/cli/commands/v1"
	remoteclient "pocketone.dev/ext/contracts/remote/v1/remoteclient"
	"pocketone.dev/ext/extkit"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

// BrowserLogin is tried first by `login` on remotes that offer OAuth (tests replace it). It returns (nil, nil) to fall
// back to the token prompt.
var BrowserLogin = remoteclient.OAuthLogin

// Commands returns the client commands: link, unlink, login, logout, whoami.
func Commands() []*cobra.Command {
	return []*cobra.Command{linkCommand(), unlinkCommand(), loginCommand(), logoutCommand(), whoamiCommand(), remoteCommand()}
}

func cwd() string {
	d, err := os.Getwd()
	if err != nil {
		return "."
	}
	return d
}

// remoteCommand answers the `remote` command there used to be.
func remoteCommand() *cobra.Command {
	return &cobra.Command{Use: "remote", Hidden: true, DisableFlagParsing: true, SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			return fmt.Errorf("`%s remote` is gone: write `%s %s`", extkit.Command, extkit.Command, newForm(args))
		}}
}

// newForm is what `remote <args>` is written as now.
func newForm(args []string) string {
	arg := func(i int, or string) string {
		if i < len(args) {
			return args[i]
		}
		return or
	}
	switch arg(0, "") {
	case "", "list", "ls":
		return "link"
	case "add":
		return "link " + arg(2, "<url>") + " --name " + arg(1, "<name>")
	case "default":
		return "link --default " + arg(1, "<name>")
	case "rm", "remove":
		return "unlink " + arg(1, "<name>")
	case "whoami":
		if len(args) > 1 {
			return "whoami --remote=" + args[1]
		}
	}
	var out []string
	remote := "--remote"
	for i := 0; i < len(args); i++ {
		if (args[i] == "-r" || args[i] == "--remote") && i+1 < len(args) {
			remote = "--remote=" + args[i+1]
			i++
			continue
		}
		if v, ok := strings.CutPrefix(args[i], "--remote="); ok {
			remote = "--remote=" + v
			continue
		}
		out = append(out, args[i])
	}
	return strings.Join(append(out, remote), " ")
}

// listRemotes prints the app in this folder and the project's remotes.
func listRemotes(out io.Writer) error {
	p, err := remoteclient.LoadProject(cwd())
	if err != nil {
		return err
	}
	creds, err := remoteclient.LoadCredentials()
	if err != nil {
		return err
	}
	if len(p.Names()) == 0 {
		fmt.Fprintln(out, "No linked apps. Link one: "+extkit.Command+" link https://myapp.example.com")
		return nil
	}
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "\tNAME\tURL\tLOGIN")
	for _, n := range p.Names() {
		r := p.Get(n)
		mark := ""
		if n == p.Default {
			mark = "*"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", mark, n, r.URL, describeLogin(n, creds.ByURL[r.Key()]))
	}
	return w.Flush()
}

func unlinkCommand() *cobra.Command {
	return clicmdv1.Client(&cobra.Command{
		Use: "unlink <name>", Short: "Removes a linked app from the project (its saved login stays; see logout)",
		Args: cobra.ExactArgs(1), SilenceUsage: true,
		RunE: func(c *cobra.Command, args []string) error {
			p, err := remoteclient.LoadProject(cwd())
			if err != nil {
				return err
			}
			if err := p.Remove(args[0]); err != nil {
				return err
			}
			if err := p.Save(); err != nil {
				return err
			}
			fmt.Fprintf(c.OutOrStdout(), "Unlinked %s.\n", args[0])
			return nil
		},
	})
}

func whoamiCommand() *cobra.Command {
	cmd := clicmdv1.Client(&cobra.Command{
		Use: "whoami", Short: "Shows who you are on the app in this folder, or on a linked one, and what it offers",
		Args: cobra.NoArgs, SilenceUsage: true,
		RunE: func(c *cobra.Command, _ []string) error {
			cl, err := openNamed(c, "")
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(c.Context(), 20*time.Second)
			defer cancel()
			w, err := cl.Whoami(ctx)
			if remoteclient.IsStatus(err, http.StatusUnauthorized) { // a saved login that was revoked
				cl.Token = ""
				w, err = cl.Whoami(ctx)
			}
			if err != nil {
				return err
			}
			out := c.OutOrStdout()
			fmt.Fprintf(out, "%s (%s)\n", cl.Remote.Name, cl.Remote.Where())
			if w.Auth == nil {
				fmt.Fprintln(out, "  not logged in")
			} else {
				sc := "all"
				if len(w.Scopes) > 0 {
					sc = strings.Join(w.Scopes, ", ")
				}
				fmt.Fprintf(out, "  %s in %s, via %s (%s), scopes: %s\n", w.Auth.Email, w.Auth.Collection, w.Via, cl.TokenSource, sc)
			}
			for _, c := range w.Contracts {
				fmt.Fprintf(out, "  offers %s at /api/_c/%s\n", c, c)
			}
			return nil
		},
	})
	clicmdv1.RemoteFlag(cmd)
	return cmd
}

// openNamed is the app c is about, signed in or not: the remote named arg or by --remote, else the app in this folder.
func openNamed(c *cobra.Command, arg string) (*remoteclient.Client, error) {
	name, given := clicmdv1.RemoteName(c.Flags())
	if arg != "" && c.Flags().Changed("remote") && (!given || name != arg) {
		return nil, fmt.Errorf("name the app once: %s, or --remote=%s", arg, arg)
	}
	if arg != "" && arg != remoteclient.LocalName {
		name, given = arg, true
	}
	if !given {
		return clicmdv1.From(c).Local()
	}
	cl, err := remoteclient.Open(cwd(), name)
	if cl == nil {
		return nil, err
	}
	return cl, nil
}

func describeLogin(name string, cr *remoteclient.Credential) string {
	if tok, src := remoteclient.EnvToken(); tok != "" {
		return src
	}
	if cr == nil {
		return "-"
	}
	s := cr.Via
	if cr.Email != "" {
		s = cr.Email + " (" + cr.Via + ")"
	}
	if !cr.Expires.IsZero() {
		if time.Now().After(cr.Expires) {
			s += ", expired"
		} else {
			s += ", until " + cr.Expires.Format("2006-01-02")
		}
	}
	return s
}

func first(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

type loginFlags struct {
	token      string
	tokenStdin bool
	device     bool
	noBrowser  bool
}

func (f *loginFlags) bind(c *cobra.Command) {
	c.Flags().StringVar(&f.token, "token", "", "use this API token (pbt_..., a PocketHost token, or a JWT)")
	c.Flags().BoolVar(&f.tokenStdin, "token-stdin", false, "read the token from stdin")
	c.Flags().BoolVar(&f.device, "device", false, "sign in on another device with a code (SSH, headless)")
	c.Flags().BoolVar(&f.noBrowser, "no-browser", false, "print the sign-in URL instead of opening a browser")
}

func loginCommand() *cobra.Command {
	var f loginFlags
	c := &cobra.Command{
		Use:   "login [remote]",
		Short: "Signs in to the app in this folder, or to a linked one, and saves the login",
		Long: "Signs in to the app in this folder, or to the linked app you name: in the browser when the app offers OAuth (--device for a code on another device), " +
			"else with a superuser's email and password (or a pasted API token). A superuser with multi-factor " +
			"authentication on is also asked for the one-time code the remote emails.",
		Args: cobra.MaximumNArgs(1), SilenceUsage: true,
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := openNamed(c, first(args))
			if err != nil {
				return err
			}
			return runLogin(c, cl, f)
		},
	}
	f.bind(c)
	clicmdv1.RemoteFlag(c)
	return clicmdv1.Client(c)
}

func linkCommand() *cobra.Command {
	var (
		f    loginFlags
		name string
		def  string
		yes  bool
	)
	c := &cobra.Command{
		Use:   "link [url] [token]",
		Short: "Links another app to the project and signs in to it, or lists the linked ones",
		Long: "Links another app to the project under a name (--name, else \"default\") and signs in to it. Commands then run " +
			"on it with --remote=<name>. Without a URL it lists the linked apps, the default one marked with *. They're kept in " +
			".pocketbase/remotes.json, which you commit; ones only for this machine go in .pocketbase/remotes.local.json.",
		Example: "link https://myapp.example.com --name prod\nlink https://myapp.pockethost.io ph_pat_...\nlink\nlink --default prod",
		Args:    cobra.MaximumNArgs(2), SilenceUsage: true,
		RunE: func(c *cobra.Command, args []string) error {
			p, err := remoteclient.LoadProject(cwd())
			if err != nil {
				return err
			}
			if def != "" {
				if len(args) > 0 {
					return fmt.Errorf("--default takes the name of a linked app, and no URL")
				}
				if p.Get(def) == nil {
					return fmt.Errorf("no remote %q", def)
				}
				p.Default = def
				return p.Save()
			}
			if len(args) == 0 {
				return listRemotes(c.OutOrStdout())
			}
			if p.Local[name] != nil {
				return fmt.Errorf("%s is in .pocketbase/remotes.local.json already, which wins; choose another --name", name)
			}
			old := p.Remotes[name]
			r, err := p.Add(name, args[0])
			if err != nil {
				return err
			}
			if old != nil && old.URL != r.URL && !yes {
				if err := confirmReplace(c, old, r); err != nil {
					return err
				}
			}
			if p.Default == "" || len(p.Remotes) == 1 {
				p.Default = r.Name
			}
			if err := p.Save(); err != nil {
				return err
			}
			fmt.Fprintf(c.OutOrStdout(), "Linked %s → %s\n", r.Name, r.URL)
			if len(args) == 2 {
				f.token = args[1]
			}
			return runLogin(c, &remoteclient.Client{Remote: r, HTTP: remoteclient.NewHTTPClient()}, f)
		},
	}
	c.Flags().StringVar(&name, "name", remoteclient.DefaultName, "remote name")
	c.Flags().StringVar(&def, "default", "", "make this linked app the one --remote and deploy use without a name")
	c.Flags().BoolVar(&yes, "yes", false, "point a remote that exists at the new URL without asking")
	f.bind(c)
	return clicmdv1.Client(c)
}

// confirmReplace asks before `link` points a remote at another app: every later command would go there. With no
// terminal to ask in, it's an error.
func confirmReplace(c *cobra.Command, old, r *remoteclient.Remote) error {
	hint := fmt.Sprintf("to keep both, link it under another name: %s link %s --name <name>", extkit.Command, r.URL)
	if !remoteclient.IsTerminal(c.InOrStdin()) {
		return fmt.Errorf("%s already points at %s; pass --yes to point it at %s, or %s", r.Name, old.URL, r.URL, hint)
	}
	fmt.Fprintf(c.OutOrStdout(), "%s points at %s. Point it at %s instead? (y/N) ", r.Name, old.URL, r.URL)
	if !readYes(c.InOrStdin()) {
		return fmt.Errorf("nothing changed; %s", hint)
	}
	return nil
}

// readYes reads one line, a byte at a time so the sign-in that follows gets the rest, and reports whether it's a yes.
func readYes(r io.Reader) bool {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := r.Read(b)
		if n > 0 && b[0] != '\n' {
			line = append(line, b[0])
		}
		if err != nil || (n > 0 && b[0] == '\n') {
			break
		}
	}
	switch strings.ToLower(strings.TrimSpace(string(line))) {
	case "y", "yes":
		return true
	}
	return false
}

func runLogin(c *cobra.Command, cl *remoteclient.Client, f loginFlags) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Minute)
	defer cancel()
	if c.Flags().Changed("token") && strings.TrimSpace(f.token) == "" {
		return errors.New("--token is empty") // an unset variable in a script; not a reason to open a browser
	}
	opts := remoteclient.LoginOptions{Token: f.token, Device: f.device, NoBrowser: f.noBrowser}.AskIn(c.InOrStdin(), c.OutOrStdout())
	if BrowserLogin != nil {
		opts.Browser = BrowserLogin
	}
	if f.tokenStdin {
		opts.TokenFrom = c.InOrStdin()
	}
	_, err := remoteclient.Login(ctx, cl, opts)
	return err
}

func logoutCommand() *cobra.Command {
	cmd := clicmdv1.Client(&cobra.Command{
		Use: "logout [remote]", Short: "Forgets the saved login for the app in this folder, or for a linked one (and revokes it, for an OAuth login)",
		Args: cobra.MaximumNArgs(1), SilenceUsage: true,
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := openNamed(c, first(args))
			if err != nil {
				return err
			}
			r := cl.Remote
			creds, err := remoteclient.LoadCredentials()
			if err != nil {
				return err
			}
			cr := creds.ByURL[r.Key()]
			if cr == nil {
				fmt.Fprintf(c.OutOrStdout(), "Not logged in to %s.\n", r.Where())
				return nil
			}
			if cr.Via == "oauth" {
				ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
				if err := remoteclient.RevokeOAuth(ctx, cl, cr); err != nil {
					fmt.Fprintf(c.ErrOrStderr(), "Couldn't revoke the login on %s (%v); revoke it in the dashboard.\n", r.Where(), err)
				}
				cancel()
			}
			delete(creds.ByURL, r.Key())
			if err := creds.Save(); err != nil {
				return err
			}
			fmt.Fprintf(c.OutOrStdout(), "Logged out of %s.\n", r.Where())
			return nil
		},
	})
	clicmdv1.RemoteFlag(cmd)
	return cmd
}
