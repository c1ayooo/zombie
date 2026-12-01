package pkg

import (
	"strings"
	"sync"

	"github.com/chainreactors/words/mask"
)

// Instance layers are typed run-time overlays over the two rule maps that are
// otherwise rebuilt from the resource bytes on every Load: the rule DSL
// (`--pwdrule`/`--userrule`/`--weakpass` look a name up in Rules) and the
// keywords (mask `{@name}` sets and the per-service default credentials
// `<service>_pwd`/`<service>_user`). Load rebuilds the global maps, so the
// overlay is stored separately, re-applied after every rebuild, and a removed
// entry restores the built-in of the same name.
//
// The name is the resource key: for a rule, the file name without `.rule`;
// for a keyword, the key itself (`common_pwd`, `top10_user`, ...). Values are
// copied on write and on read.

type ruleLayer struct {
	mu       sync.RWMutex
	builtin  map[string]string
	instance map[string]string
	applied  map[string]bool
}

type keywordLayer struct {
	mu       sync.RWMutex
	builtin  map[string][]string
	instance map[string][]string
	applied  map[string]bool
	maskKeys map[string]bool // keys this layer put into mask.SpecialWords
}

var (
	ruleInstances    = &ruleLayer{}
	keywordInstances = &keywordLayer{}
)

func cloneRules(source map[string]string) map[string]string {
	out := make(map[string]string, len(source))
	for name, rule := range source {
		out[name] = rule
	}
	return out
}

func cloneKeywords(source map[string][]string) map[string][]string {
	out := make(map[string][]string, len(source))
	for name, values := range source {
		out[name] = append([]string(nil), values...)
	}
	return out
}

// SnapshotBuiltinRules records Rules as the built-in set. LoadRules calls it
// right after the bytes rebuilt Rules and before the instance layer is put
// back; the rules it reads at that point are the built-in ones.
func SnapshotBuiltinRules() {
	ruleInstances.mu.Lock()
	defer ruleInstances.mu.Unlock()
	ruleInstances.builtin = cloneRules(Rules)
	ruleInstances.applied = make(map[string]bool)
}

// ReloadInstanceRules puts the instance layer back over the rebuilt Rules.
func ReloadInstanceRules() {
	ruleInstances.mu.Lock()
	defer ruleInstances.mu.Unlock()
	for name := range ruleInstances.applied {
		if _, ok := ruleInstances.instance[name]; ok {
			continue
		}
		restoreRuleLocked(name)
	}
	for name, rule := range ruleInstances.instance {
		Rules[name] = rule
	}
	ruleInstances.applied = make(map[string]bool, len(ruleInstances.instance))
	for name := range ruleInstances.instance {
		ruleInstances.applied[name] = true
	}
}

// SetInstanceRules replaces the whole instance rule layer.
func SetInstanceRules(next map[string]string) {
	instance := make(map[string]string, len(next))
	for name, rule := range next {
		if name = strings.TrimSpace(name); name != "" {
			instance[name] = rule
		}
	}
	ruleInstances.mu.Lock()
	defer ruleInstances.mu.Unlock()
	for name := range ruleInstances.applied {
		if _, ok := instance[name]; ok {
			continue
		}
		restoreRuleLocked(name)
	}
	for name, rule := range instance {
		Rules[name] = rule
	}
	ruleInstances.instance = instance
	ruleInstances.applied = make(map[string]bool, len(instance))
	for name := range instance {
		ruleInstances.applied[name] = true
	}
}

// AddInstanceRule adds or replaces one rule of the instance layer.
func AddInstanceRule(name, rule string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	ruleInstances.mu.Lock()
	defer ruleInstances.mu.Unlock()
	if ruleInstances.instance == nil {
		ruleInstances.instance = make(map[string]string)
	}
	if ruleInstances.applied == nil {
		ruleInstances.applied = make(map[string]bool)
	}
	ruleInstances.instance[name] = rule
	ruleInstances.applied[name] = true
	Rules[name] = rule
}

// RemoveInstanceRule drops one rule of the instance layer and puts the
// built-in of the same name back, if there is one.
func RemoveInstanceRule(name string) {
	name = strings.TrimSpace(name)
	ruleInstances.mu.Lock()
	defer ruleInstances.mu.Unlock()
	delete(ruleInstances.instance, name)
	if ruleInstances.applied[name] {
		restoreRuleLocked(name)
		delete(ruleInstances.applied, name)
	}
}

// InstanceRules returns a copy of the instance rule layer.
func InstanceRules() map[string]string {
	ruleInstances.mu.RLock()
	defer ruleInstances.mu.RUnlock()
	return cloneRules(ruleInstances.instance)
}

func restoreRuleLocked(name string) {
	if rule, ok := ruleInstances.builtin[name]; ok {
		Rules[name] = rule
		return
	}
	delete(Rules, name)
}

// syncMaskWordsLocked merges the zombie keyword keys into the words mask's
// process-global map. The map is shared with spray in the engine process, so
// replacing it would drop the other library's keys; only the keys this layer
// owns are removed when zombie drops them.
func syncMaskWordsLocked() {
	if mask.SpecialWords == nil {
		mask.SpecialWords = make(map[string][]string)
	}
	for name := range keywordInstances.maskKeys {
		if _, keep := Keywords[name]; !keep {
			delete(mask.SpecialWords, name)
		}
	}
	for name, values := range Keywords {
		mask.SpecialWords[name] = append([]string(nil), values...)
	}
	keywordInstances.maskKeys = make(map[string]bool, len(Keywords))
	for name := range Keywords {
		keywordInstances.maskKeys[name] = true
	}
}

// installLoadedKeywords publishes a fully parsed keyword set and re-applies
// the instance layer. A load that fails before this point leaves the previous
// globals untouched.
func installLoadedKeywords(next map[string][]string) {
	Keywords = next
	SnapshotBuiltinKeywords()
	ReloadInstanceKeywords()
}

// installLoadedRules is the rule-set counterpart of installLoadedKeywords.
func installLoadedRules(next map[string]string) {
	Rules = next
	SnapshotBuiltinRules()
	ReloadInstanceRules()
}

// SnapshotBuiltinKeywords records Keywords as the built-in set. LoadKeyword
// calls it right after the bytes rebuilt Keywords and before the instance
// layer is put back.
func SnapshotBuiltinKeywords() {
	keywordInstances.mu.Lock()
	defer keywordInstances.mu.Unlock()
	keywordInstances.builtin = cloneKeywords(Keywords)
	keywordInstances.applied = make(map[string]bool)
}

// ReloadInstanceKeywords puts the instance layer back over the rebuilt
// keywords and re-points the mask package at the map it lives in.
func ReloadInstanceKeywords() {
	keywordInstances.mu.Lock()
	defer keywordInstances.mu.Unlock()
	for name := range keywordInstances.applied {
		if _, ok := keywordInstances.instance[name]; ok {
			continue
		}
		restoreKeywordLocked(name)
	}
	for name, values := range keywordInstances.instance {
		Keywords[name] = append([]string(nil), values...)
	}
	keywordInstances.applied = make(map[string]bool, len(keywordInstances.instance))
	for name := range keywordInstances.instance {
		keywordInstances.applied[name] = true
	}
	syncMaskWordsLocked()
}

// SetInstanceKeywords replaces the whole instance keyword layer.
func SetInstanceKeywords(next map[string][]string) {
	instance := make(map[string][]string, len(next))
	for name, values := range next {
		if name = strings.TrimSpace(name); name != "" {
			instance[name] = append([]string(nil), values...)
		}
	}
	keywordInstances.mu.Lock()
	defer keywordInstances.mu.Unlock()
	for name := range keywordInstances.applied {
		if _, ok := instance[name]; ok {
			continue
		}
		restoreKeywordLocked(name)
	}
	for name, values := range instance {
		Keywords[name] = append([]string(nil), values...)
	}
	keywordInstances.instance = instance
	keywordInstances.applied = make(map[string]bool, len(instance))
	for name := range instance {
		keywordInstances.applied[name] = true
	}
	syncMaskWordsLocked()
}

// AddInstanceKeyword adds or replaces one keyword of the instance layer.
func AddInstanceKeyword(name string, values []string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	keywordInstances.mu.Lock()
	defer keywordInstances.mu.Unlock()
	if keywordInstances.instance == nil {
		keywordInstances.instance = make(map[string][]string)
	}
	if keywordInstances.applied == nil {
		keywordInstances.applied = make(map[string]bool)
	}
	keywordInstances.instance[name] = append([]string(nil), values...)
	keywordInstances.applied[name] = true
	Keywords[name] = append([]string(nil), values...)
	syncMaskWordsLocked()
}

// RemoveInstanceKeyword drops one keyword of the instance layer and puts the
// built-in of the same name back, if there is one.
func RemoveInstanceKeyword(name string) {
	name = strings.TrimSpace(name)
	keywordInstances.mu.Lock()
	defer keywordInstances.mu.Unlock()
	delete(keywordInstances.instance, name)
	if keywordInstances.applied[name] {
		restoreKeywordLocked(name)
		delete(keywordInstances.applied, name)
	}
	syncMaskWordsLocked()
}

// InstanceKeywords returns a copy of the instance keyword layer.
func InstanceKeywords() map[string][]string {
	keywordInstances.mu.RLock()
	defer keywordInstances.mu.RUnlock()
	return cloneKeywords(keywordInstances.instance)
}

func restoreKeywordLocked(name string) {
	if values, ok := keywordInstances.builtin[name]; ok {
		Keywords[name] = append([]string(nil), values...)
		return
	}
	delete(Keywords, name)
}
