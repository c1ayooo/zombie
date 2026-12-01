package pkg

import (
	"strings"
	"sync"

	"github.com/chainreactors/fingers/resources"
	"github.com/chainreactors/utils"
)

// The port presets are a process global (fingers/resources.PrePort) that LoadPorts
// rebuilds from the resource bytes. The instance layer holds presets that are
// not in those bytes — an operator's or a generated port table — and is merged
// over them on every rebuild, so an entry survives a reload and a removed one
// gives the built-in back. An instance entry with a built-in's name replaces it
// (ports and tags both); a new name is appended.
//
// The name is the preset name as written (`top1`, `web`, ...); matching is
// case-insensitive and the value is trimmed.

type portLayer struct {
	sync.RWMutex
	builtin  []*utils.PortConfig
	instance []*utils.PortConfig
	ready    bool // a Load* has captured the built-ins
}

var portInstances = &portLayer{}

func clonePortConfigs(configs []*utils.PortConfig) []*utils.PortConfig {
	out := make([]*utils.PortConfig, 0, len(configs))
	for _, config := range configs {
		if config == nil {
			continue
		}
		out = append(out, &utils.PortConfig{
			Name:  config.Name,
			Ports: append([]string(nil), config.Ports...),
			Tags:  append([]string(nil), config.Tags...),
		})
	}
	return out
}

func portName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// mergeInstancePortPresets records the built-in presets of a load and returns
// the built-in set with the instance layer applied. LoadPorts calls it with
// the bytes it just parsed.
func mergeInstancePortPresets(builtin []*utils.PortConfig) []*utils.PortConfig {
	portInstances.Lock()
	defer portInstances.Unlock()
	portInstances.builtin = clonePortConfigs(builtin)
	portInstances.ready = true
	return mergedPortPresetsLocked()
}

func mergedPortPresetsLocked() []*utils.PortConfig {
	replacements := make(map[string]*utils.PortConfig, len(portInstances.instance))
	for _, config := range portInstances.instance {
		replacements[portName(config.Name)] = config
	}
	merged := make([]*utils.PortConfig, 0, len(portInstances.builtin)+len(portInstances.instance))
	for _, config := range portInstances.builtin {
		if replacement, ok := replacements[portName(config.Name)]; ok {
			merged = append(merged, replacement)
			delete(replacements, portName(config.Name))
			continue
		}
		merged = append(merged, config)
	}
	for _, config := range portInstances.instance {
		if _, ok := replacements[portName(config.Name)]; ok {
			merged = append(merged, config)
			delete(replacements, portName(config.Name))
		}
	}
	return merged
}

// rebuildPortPresetsLocked puts the merged set into the process global.
func rebuildPortPresetsLocked() {
	if !portInstances.ready {
		// The first Load* has not captured the built-ins yet; publishing here
		// would drop them from the process global until that Load*. The next
		// merge publishes the built-ins and the instance layer together.
		return
	}
	resources.PrePort = utils.NewPortPreset(mergedPortPresetsLocked())
}

// SetInstancePortPresets replaces the whole instance port layer.
func SetInstancePortPresets(configs []*utils.PortConfig) {
	portInstances.Lock()
	defer portInstances.Unlock()
	portInstances.instance = clonePortConfigs(configs)
	rebuildPortPresetsLocked()
}

// AddInstancePortPreset adds or replaces one port preset of the instance layer.
func AddInstancePortPreset(config *utils.PortConfig) {
	if config == nil || portName(config.Name) == "" {
		return
	}
	portInstances.Lock()
	defer portInstances.Unlock()
	for i, existing := range portInstances.instance {
		if portName(existing.Name) == portName(config.Name) {
			portInstances.instance[i] = clonePortConfigs([]*utils.PortConfig{config})[0]
			rebuildPortPresetsLocked()
			return
		}
	}
	portInstances.instance = append(portInstances.instance, clonePortConfigs([]*utils.PortConfig{config})[0])
	rebuildPortPresetsLocked()
}

// RemoveInstancePortPreset drops one preset of the instance layer and restores
// the built-in of the same name, if there is one.
func RemoveInstancePortPreset(name string) {
	name = portName(name)
	if name == "" {
		return
	}
	portInstances.Lock()
	defer portInstances.Unlock()
	kept := portInstances.instance[:0]
	for _, config := range portInstances.instance {
		if portName(config.Name) != name {
			kept = append(kept, config)
		}
	}
	portInstances.instance = kept
	rebuildPortPresetsLocked()
}

// InstancePortPresets returns a copy of the instance port layer.
func InstancePortPresets() []*utils.PortConfig {
	portInstances.RLock()
	defer portInstances.RUnlock()
	return clonePortConfigs(portInstances.instance)
}
