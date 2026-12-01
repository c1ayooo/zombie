package pkg

import (
	"strings"
	"sync"

	"github.com/chainreactors/fingers/fingers"
	templates "github.com/chainreactors/neutron/templates"
	"github.com/chainreactors/parsers"
)

// Live sources let an embedder supply what its own running engines hold now.
// Load rebuilds zombie's globals from the resource bytes on every call; with a
// source installed, the same rebuild reads the live engine instead, so a rule
// added to that engine reaches the next zombie call without a restart. A nil
// source keeps the embedded bytes, which is what a standalone zombie and a
// node without hot reload use.

// FingersSource returns the fingerprint engine services are recognised with.
type FingersSource func() *fingers.FingersEngine

// TemplatesSource returns the info.zombie templates turned into services.
type TemplatesSource func() []*templates.Template

var liveSources struct {
	sync.RWMutex
	fingers   FingersSource
	templates TemplatesSource
	// services and aliases are what the last live template load registered,
	// so a template that is gone can be taken out of the process globals
	// instead of left behind.
	services map[string]bool
	aliases  map[string]string
}

// SetLiveFingers installs the fingerprint source; Load reads it from the next
// call on. nil removes it.
func SetLiveFingers(source FingersSource) {
	liveSources.Lock()
	defer liveSources.Unlock()
	liveSources.fingers = source
}

// SetLiveTemplates installs the template source; Load reads it from the next
// call on. nil removes it.
func SetLiveTemplates(source TemplatesSource) {
	liveSources.Lock()
	defer liveSources.Unlock()
	liveSources.templates = source
}

// liveFingers returns the engine the installed source holds now, or nil.
func liveFingers() (*fingers.FingersEngine, bool) {
	liveSources.RLock()
	source := liveSources.fingers
	liveSources.RUnlock()
	if source == nil {
		return nil, false
	}
	return source(), true
}

// liveTemplates returns the templates the installed source holds now and
// whether a source is installed at all: an installed source that returns an
// empty set must clear zombie's services, not fall back to the bytes.
func liveTemplates() ([]*templates.Template, bool) {
	liveSources.RLock()
	source := liveSources.templates
	liveSources.RUnlock()
	if source == nil {
		return nil, false
	}
	return source(), true
}

// registerLiveTemplates replaces the services, templates and service aliases
// the previous live load registered. The templates come from an engine that
// already compiled them, so they are not compiled again.
func registerLiveTemplates(live []*templates.Template) {
	services := make(map[string]bool)
	aliases := make(map[string]string)
	for _, template := range live {
		if template == nil || template.Info.Zombie == "" {
			continue
		}
		name := template.Info.Zombie
		services[name] = true
		Services.Register(&Service{Name: name, Source: NeutronSource})
		TemplateMap[name] = template
		for _, tag := range template.GetTags() {
			aliases[strings.ToLower(tag)] = name
			parsers.ZombieMap[strings.ToLower(tag)] = name
		}
		for _, finger := range template.Fingers {
			aliases[finger] = name
			parsers.ZombieMap[finger] = name
		}
	}
	liveSources.Lock()
	previousServices, previousAliases := liveSources.services, liveSources.aliases
	liveSources.services, liveSources.aliases = services, aliases
	liveSources.Unlock()
	for name := range previousServices {
		if services[name] {
			continue
		}
		if service, ok := Services.Plugins[name]; ok && service.Source == NeutronSource {
			delete(Services.Plugins, name)
			for alias, target := range Services.Aliases {
				if target.Name == name {
					delete(Services.Aliases, alias)
				}
			}
		}
		delete(TemplateMap, name)
	}
	for alias, target := range previousAliases {
		if _, keep := aliases[alias]; keep {
			continue
		}
		// The map is shared with gogo in the engine process. Only remove an
		// alias this withdrawal owns; another library may have written it
		// after the live load.
		if current, ok := parsers.ZombieMap[alias]; ok && current == target {
			delete(parsers.ZombieMap, alias)
		}
	}
	parsers.RegisterZombieServiceAlias()
}
