package standard

import (
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/superdash"
)

// Switch is the pocketone.yaml section of a standard member that has no section of its own: `api-tokens: {enabled: false}`
// turns api-tokens off on a single app, and extensions that require it turn off too.
type Switch struct {
	Enabled *bool `yaml:"enabled" doc:"On unless false. Extensions that require it turn off too, and the startup lines say why."`
}

// switchMembers are the standard members without a section of their own. The section of a member that has one has the
// same `enabled` key.
var switchMembers = []string{"settings", "templates", "api-tokens", "api-url", "oauth-server", "remotes", "mcp", "llms-txt", "sitemap-xml", "pages", "ses", "deploy", "uicache", "kv", "files", "roles", "llm-chat", "llm-search"}

// switches are their sections, registered at init so the config file's check knows them before the set is built.
var switches = map[string]*extkit.Section[Switch]{}

func init() {
	for _, name := range switchMembers {
		if extkit.IsSection(name) { // the member got a section of its own
			continue
		}
		switches[name] = extkit.NewSection(name, Switch{}, "Turns the "+name+" extension off on a single app (`enabled: false`). On a multisite host it doesn't reach the instances: use pocker's isolate_config, or an instance's `extensions."+name+"`.")
	}
}

// ConfiguredSwitches is the settings layer a single app reads from pocketone.yaml: the `enabled` key of the section
// named after the extension, and superdash's settings. An extension with `enabled: false` there isn't registered.
// RegisterWith uses it; Pocker passes its isolate_config section, then each instance's own `extensions.<name>`.
func ConfiguredSwitches(name string) extkit.Config {
	if name == superdash.Name { // all its settings
		if v, found := superdash.Section.Get(); found {
			return extkit.Config{v.Layer()}
		}
		return nil
	}
	if on := extkit.SectionEnabled(name); on != nil {
		return extkit.Config{{"enabled": *on}}
	}
	return nil
}
