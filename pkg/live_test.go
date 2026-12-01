package pkg

import (
	"testing"

	"github.com/chainreactors/fingers/fingers"
	"github.com/chainreactors/neutron/templates"
	"github.com/chainreactors/parsers"
)

func liveTemplate(service string, fingersList ...string) *templates.Template {
	tmpl := &templates.Template{}
	tmpl.Info.Zombie = service
	tmpl.Fingers = append([]string(nil), fingersList...)
	return tmpl
}

// A live template withdrawal may only delete a ZombieMap alias whose current
// value is the removed zombie service. An alias another library (gogo) wrote
// after the live load must survive.
func TestLiveTemplateWithdrawalKeepsForeignAlias(t *testing.T) {
	t.Cleanup(func() {
		SetLiveTemplates(nil)
		delete(parsers.ZombieMap, "shared-alias")
		delete(parsers.ZombieMap, "zombie-alias")
		_ = LoadTemplates()
	})

	SetLiveTemplates(func() []*templates.Template {
		return []*templates.Template{liveTemplate("zombie-svc", "shared-alias")}
	})
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates (live): %v", err)
	}

	// gogo writes the same alias after the live load.
	parsers.ZombieMap["shared-alias"] = "gogo-svc"

	SetLiveTemplates(func() []*templates.Template { return nil })
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates (withdraw): %v", err)
	}
	if got := parsers.ZombieMap["shared-alias"]; got != "gogo-svc" {
		t.Fatalf("the withdrawal deleted another library's alias: %q", got)
	}

	// A zombie-owned alias is still withdrawn.
	SetLiveTemplates(func() []*templates.Template {
		return []*templates.Template{liveTemplate("zombie-svc", "zombie-alias")}
	})
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates (second live): %v", err)
	}
	SetLiveTemplates(func() []*templates.Template { return nil })
	if err := LoadTemplates(); err != nil {
		t.Fatalf("LoadTemplates (second withdraw): %v", err)
	}
	if _, ok := parsers.ZombieMap["zombie-alias"]; ok {
		t.Fatal("a zombie-owned alias survived its template's removal")
	}
}

// A live finger source that is installed but returns nil must not fall back to
// the embedded bytes; the fallback would hide that the engine had no fingers.
func TestLiveFingerSourceNilDoesNotFallBackToBytes(t *testing.T) {
	old := FingersEngine
	t.Cleanup(func() {
		SetLiveFingers(nil)
		FingersEngine = old
	})

	SetLiveFingers(func() *fingers.FingersEngine { return nil })
	if err := LoadFingers(); err != nil {
		t.Fatalf("LoadFingers: %v", err)
	}
	if FingersEngine != nil {
		t.Fatal("LoadFingers fell back to the embedded bytes when the live source returned nil")
	}
}
