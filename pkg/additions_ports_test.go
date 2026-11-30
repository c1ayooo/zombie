package pkg

import (
	"testing"

	"github.com/chainreactors/fingers/resources"
	"github.com/chainreactors/utils"
)

func choicePorts(preset *utils.PortPreset, name string) []string {
	if preset == nil {
		return nil
	}
	return preset.ChoicePort(name)
}

func samePorts(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// The port instance layer survives the rebuild, overrides a built-in of the
// same name, restores it on removal, and replaces the whole layer.
func TestInstancePortPresetLayer(t *testing.T) {
	if err := LoadPorts(); err != nil {
		t.Fatalf("LoadPorts: %v", err)
	}
	builtinName := ""
	for name := range resources.PrePort.NameMap {
		builtinName = name
		break
	}
	if builtinName == "" {
		t.Fatal("the built-ins hold no port preset")
	}
	builtinPorts := append([]string(nil), choicePorts(resources.PrePort, builtinName)...)

	AddInstancePortPreset(&utils.PortConfig{Name: "brick-ports", Ports: []string{"31337"}})
	if got := choicePorts(resources.PrePort, "brick-ports"); !samePorts(got, []string{"31337"}) {
		t.Fatalf("the added preset resolves to %v", got)
	}
	if err := LoadPorts(); err != nil {
		t.Fatalf("LoadPorts: %v", err)
	}
	if got := choicePorts(resources.PrePort, "brick-ports"); !samePorts(got, []string{"31337"}) {
		t.Fatalf("the added preset after a rebuild resolves to %v, want it to stay", got)
	}

	AddInstancePortPreset(&utils.PortConfig{Name: builtinName, Ports: []string{"31338"}})
	if err := LoadPorts(); err != nil {
		t.Fatalf("LoadPorts: %v", err)
	}
	if got := choicePorts(resources.PrePort, builtinName); !samePorts(got, []string{"31338"}) {
		t.Fatalf("the overridden preset after a rebuild resolves to %v, want the instance entry", got)
	}

	RemoveInstancePortPreset(builtinName)
	if got := choicePorts(resources.PrePort, builtinName); !samePorts(got, builtinPorts) {
		t.Fatalf("the preset after removing the override resolves to %v, want the built-in %v", got, builtinPorts)
	}
	RemoveInstancePortPreset("brick-ports")
	if got := choicePorts(resources.PrePort, "brick-ports"); !samePorts(got, []string{"brick-ports"}) {
		t.Fatalf("the removed preset still resolves to %v", got)
	}

	// Second change: adding the same name again replaces the entry.
	AddInstancePortPreset(&utils.PortConfig{Name: "brick-ports", Ports: []string{"31339"}})
	AddInstancePortPreset(&utils.PortConfig{Name: "brick-ports", Ports: []string{"31340"}})
	if got := choicePorts(resources.PrePort, "brick-ports"); !samePorts(got, []string{"31340"}) {
		t.Fatalf("the rewritten preset resolves to %v", got)
	}

	SetInstancePortPresets([]*utils.PortConfig{{Name: "brick-whole", Ports: []string{"31341"}}})
	if err := LoadPorts(); err != nil {
		t.Fatalf("LoadPorts: %v", err)
	}
	if got := InstancePortPresets(); len(got) != 1 || got[0].Name != "brick-whole" {
		t.Fatalf("the instance layer after a whole replace = %v", got)
	}
	if got := choicePorts(resources.PrePort, "brick-whole"); !samePorts(got, []string{"31341"}) {
		t.Fatalf("the replaced layer preset resolves to %v", got)
	}
	SetInstancePortPresets(nil)
}
