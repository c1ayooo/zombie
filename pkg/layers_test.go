package pkg

import (
	"reflect"
	"testing"

	"github.com/chainreactors/words/mask"
)

// freshLayers starts a test from the built-in state: the instance layers are
// empty and the globals are the embedded sets.
func freshLayers(t *testing.T) {
	t.Helper()
	ruleInstances = &ruleLayer{}
	keywordInstances = &keywordLayer{}
	if err := LoadRules(); err != nil {
		t.Fatalf("LoadRules: %v", err)
	}
	if err := LoadKeyword(); err != nil {
		t.Fatalf("LoadKeyword: %v", err)
	}
}

func TestInstanceRulesLayer(t *testing.T) {
	freshLayers(t)
	builtin, ok := Rules["weakpass"]
	if !ok {
		t.Fatal("the built-in weakpass rule is missing")
	}

	// Add an instance-only rule; it is there at once and after a rebuild.
	AddInstanceRule("brick-rule", "u")
	if got := Rules["brick-rule"]; got != "u" {
		t.Fatalf("added rule = %q", got)
	}
	if err := LoadRules(); err != nil {
		t.Fatalf("LoadRules: %v", err)
	}
	if got := Rules["brick-rule"]; got != "u" {
		t.Fatalf("added rule after a rebuild = %q, want it to stay", got)
	}

	// A second change overrides a built-in; the instance text must win after
	// every rebuild.
	AddInstanceRule("weakpass", "u")
	if err := LoadRules(); err != nil {
		t.Fatalf("LoadRules: %v", err)
	}
	if got := Rules["weakpass"]; got != "u" {
		t.Fatalf("the override was lost on rebuild (%d bytes, want 1)", len(got))
	}

	// Removing the override puts the built-in back at once.
	RemoveInstanceRule("weakpass")
	if got := Rules["weakpass"]; got != builtin {
		t.Fatalf("rule after removing the override = %q, want the built-in back", got)
	}
	// Removing an instance-only rule removes the key (there is no built-in).
	RemoveInstanceRule("brick-rule")
	if _, ok := Rules["brick-rule"]; ok {
		t.Fatal("the instance-only rule is still there after removal")
	}

	// The layer is readable as a copy.
	AddInstanceRule("brick-rule", "u")
	if got := InstanceRules()["brick-rule"]; got != "u" {
		t.Fatalf("InstanceRules = %v", InstanceRules())
	}
	copied := InstanceRules()
	copied["brick-rule"] = "changed"
	if got := InstanceRules()["brick-rule"]; got != "u" {
		t.Fatal("InstanceRules returned an aliased map")
	}
}

func TestInstanceRulesWholeLayer(t *testing.T) {
	freshLayers(t)
	AddInstanceRule("first", "u")
	SetInstanceRules(map[string]string{"second": "u"})
	if _, ok := Rules["first"]; ok {
		t.Fatal("the replaced rule is still there")
	}
	if got := Rules["second"]; got != "u" {
		t.Fatalf("replaced layer rule = %q", got)
	}
	if err := LoadRules(); err != nil {
		t.Fatalf("LoadRules: %v", err)
	}
	if got := Rules["second"]; got != "u" {
		t.Fatalf("replaced layer rule after a rebuild = %q, want it to stay", got)
	}
	// An empty layer clears the globals back to the built-ins.
	SetInstanceRules(nil)
	if _, ok := Rules["second"]; ok {
		t.Fatal("the cleared rule is still there")
	}
}

func TestInstanceKeywordsLayer(t *testing.T) {
	freshLayers(t)
	builtin := append([]string(nil), Keywords["common_pwd"]...)
	if len(builtin) == 0 {
		t.Fatal("the built-in common_pwd keyword is missing")
	}

	// Add an instance-only keyword; it is there at once, after a rebuild, and
	// the mask package reads the same map.
	AddInstanceKeyword("brick_kw", []string{"kwone", "kwtwo"})
	if err := LoadKeyword(); err != nil {
		t.Fatalf("LoadKeyword: %v", err)
	}
	if got := Keywords["brick_kw"]; len(got) != 2 || got[0] != "kwone" {
		t.Fatalf("added keyword after a rebuild = %v", got)
	}
	if got := mask.SpecialWords["brick_kw"]; len(got) != 2 {
		t.Fatalf("mask keywords = %v, want the instance keyword", got)
	}

	// Override a built-in; the instance list wins after every rebuild.
	AddInstanceKeyword("common_pwd", []string{"brickcommon"})
	if err := LoadKeyword(); err != nil {
		t.Fatalf("LoadKeyword: %v", err)
	}
	if got := Keywords["common_pwd"]; len(got) != 1 || got[0] != "brickcommon" {
		t.Fatalf("the keyword override was lost on rebuild (%d values, want 1)", len(got))
	}

	// Removing the override puts the built-in back at once.
	RemoveInstanceKeyword("common_pwd")
	if got := Keywords["common_pwd"]; len(got) != len(builtin) {
		t.Fatalf("keyword after removing the override = %v, want the built-in back", got)
	}
	RemoveInstanceKeyword("brick_kw")
	if _, ok := Keywords["brick_kw"]; ok {
		t.Fatal("the instance-only keyword is still there after removal")
	}

	// Whole-layer replace.
	AddInstanceKeyword("first", []string{"one"})
	SetInstanceKeywords(map[string][]string{"second": []string{"two"}})
	if _, ok := Keywords["first"]; ok {
		t.Fatal("the replaced keyword is still there")
	}
	if got := Keywords["second"]; len(got) != 1 || got[0] != "two" {
		t.Fatalf("replaced layer keyword = %v", got)
	}
	// Values are copies: mutating the argument does not change the layer.
	values := []string{"two"}
	SetInstanceKeywords(map[string][]string{"second": values})
	values[0] = "changed"
	if got := InstanceKeywords()["second"]; len(got) != 1 || got[0] != "two" {
		t.Fatal("InstanceKeywords returned an aliased value")
	}
}

// mask.SpecialWords is shared with spray in the engine process. A zombie load
// must merge its keys into the existing map instead of replacing it, and a
// zombie key it drops must be removed from the map.
func TestLoadKeywordMergesMaskInsteadOfReplacing(t *testing.T) {
	freshLayers(t)
	mask.SpecialWords["foreign-key"] = []string{"foreign-value"}
	t.Cleanup(func() { delete(mask.SpecialWords, "foreign-key") })

	if err := LoadKeyword(); err != nil {
		t.Fatalf("LoadKeyword: %v", err)
	}
	if _, ok := mask.SpecialWords["foreign-key"]; !ok {
		t.Fatal("LoadKeyword replaced mask.SpecialWords and dropped another library's key")
	}

	AddInstanceKeyword("brick_kw", []string{"kwone"})
	if _, ok := mask.SpecialWords["foreign-key"]; !ok {
		t.Fatal("AddInstanceKeyword dropped another library's key")
	}
	RemoveInstanceKeyword("brick_kw")
	if _, ok := mask.SpecialWords["brick_kw"]; ok {
		t.Fatal("a removed zombie keyword is still in mask.SpecialWords")
	}
	if _, ok := mask.SpecialWords["foreign-key"]; !ok {
		t.Fatal("RemoveInstanceKeyword dropped another library's key")
	}
}

func TestLoadKeywordAndRulesKeepGlobalsOnParseError(t *testing.T) {
	freshLayers(t)
	beforeKeyword := append([]string(nil), Keywords["common_pwd"]...)
	beforeMask := append([]string(nil), mask.SpecialWords["common_pwd"]...)
	beforeRule := Rules["weakpass"]
	if len(beforeKeyword) == 0 || beforeRule == "" {
		t.Fatal("the built-in keyword/rule is missing")
	}

	SetResourceProvider(func(typ string) []byte {
		switch typ {
		case "zombie_common", "zombie_rule":
			return []byte("broken: [")
		}
		return nil
	})
	t.Cleanup(func() {
		SetResourceProvider(nil)
		_ = LoadKeyword()
		_ = LoadRules()
	})

	if err := LoadKeyword(); err == nil {
		t.Fatal("LoadKeyword accepted a malformed zombie_common")
	}
	if !reflect.DeepEqual(Keywords["common_pwd"], beforeKeyword) {
		t.Fatalf("Keywords changed on the error path: %v; want %v", Keywords["common_pwd"], beforeKeyword)
	}
	if !reflect.DeepEqual(mask.SpecialWords["common_pwd"], beforeMask) {
		t.Fatalf("mask.SpecialWords changed on the error path: %v; want %v", mask.SpecialWords["common_pwd"], beforeMask)
	}

	if err := LoadRules(); err == nil {
		t.Fatal("LoadRules accepted a malformed zombie_rule")
	}
	if got := Rules["weakpass"]; got != beforeRule {
		t.Fatalf("Rules changed on the error path: %q; want %q", got, beforeRule)
	}
}
