# 4zrcin fork of zombie

4zrcin uses this fork of [chainreactors/zombie](https://github.com/chainreactors/zombie)
for the scan node's zombie engine. The module path stays
`github.com/chainreactors/zombie`; the module root is the repository root.

The engine (`cyber-harness`) and the shell (`4zrcin`) both consume the
maintained branch through a `replace`:

```
github.com/chainreactors/zombie => github.com/c1ayooo/zombie <pseudo-version>
```

## Remotes and branches

| Remote | Branch | Role |
|---|---|---|
| `upstream` | `master` | Upstream source: https://github.com/chainreactors/zombie |
| `upstream` | `fix/v1.3-outputch-race` | Upstream v1.3 fix line the pin was taken from |
| `origin` | `master` | Mirror branch: https://github.com/c1ayooo/zombie |
| `origin` | `4z/additions` | Maintained 4zrcin fork |

`origin/master` is byte-identical to `upstream/master` at fork creation
(`da3d93ff10088619d651a3f1283ff51506f060c3`). It is a mirror and must never be
modified; all fork work lands on `4z/additions`.

The maintained branch is cut from the commit 4zrcin pins:
`0d0df6fa50f53be7ed1f328a0389097ce7bae77c`
(`v1.3.1-0.20260809133033-0d0df6fa50f5`). That commit is the tip of upstream's
`fix/v1.3-outputch-race` branch and is **not** on `master`: the merge base with
`master` is `2e266953929cabb2c0c2c836d98f0805c5aabf5a`, and `master` has moved
on to the v2 line. Rebasing onto `master` therefore carries a version jump and
must be validated before the pin moves.

The `templates` submodule (`https://github.com/chainreactors/gogo-templates`,
path `templates`) must be initialized to run the tests:
`git submodule update --init`.

## Sync upstream

Fetch the mirror and upstream separately, then rebase the maintained branch
onto the upstream commit 4zrcin wants to pin:

```sh
git remote add upstream https://github.com/chainreactors/zombie   # once
git fetch origin
git fetch upstream
git rev-list --left-right --count upstream/master...origin/4z/additions
git worktree add -b chore/zombie-sync ../zombie-sync origin/4z/additions
git -C ../zombie-sync rebase <the upstream commit to pin>
```

The base commit is on the upstream v1.3 fix line, not `master` (see above).
Either rebase onto the next commit of that line, or rebase onto `master` and
re-validate the v1.3 output-race fix; record which base was used. Run the tests
below on the rebased branch. Publish the result as a fast-forward of
`origin/4z/additions`; never force-push `origin/master`. After publishing,
bump the pseudo-version in both `go.mod` files (cyber-harness and 4zrcin),
run `go mod tidy` there, and rebuild both repositories.

## Local patches

### Registered upstream files by exact path

| Upstream file | Patch | Budget | Reason | Test | Rollback |
| --- | --- | --- | --- | --- | --- |
| `pkg/loader.go` | `LoadFingers` returns the live fingerprint engine when a source is installed; `LoadTemplates` registers the live templates instead of unmarshalling the bytes; `LoadRules`/`LoadKeyword` parse into a temporary map, install it only on success, and then re-apply the instance rule/keyword layers; the keyword install merges into the shared `mask.SpecialWords` map instead of replacing it; `LoadPorts` merges the instance port presets over the parsed built-ins | 17 added lines, 6 removed (measured against the maintained base `0d0df6f`) | `pkg.Load()` rebuilds both sets from the resource bytes on every call, so instance rules never reach a call. The sources and the registration logic live in the fork-owned `pkg/live.go`; the hook is only the early return | `go test ./...` plus the engine's `TestHotFingerIsUsedByTheNextZombieServiceCheck` and `TestHotZombieTemplateIsListedByTheNextZombieCall` (cyber-harness `tools/scan/engine`) | delete the two early-return blocks; `pkg.Load()` is back on the bytes |

### Local patches

- **Live rule sources (2026-12-01, 4zrcin ticket 37-06).** With no source
  installed, `pkg.Load()` behaves exactly as before. With one installed,
  `LoadFingers` takes the engine the source holds now and `LoadTemplates`
  registers the `info.zombie` templates it holds now, already compiled by the
  caller's engine. `registerLiveTemplates` also withdraws the services,
  template-map entries and parser aliases of templates that are gone, because
  the process globals are never rebuilt from scratch; see `pkg/live.go`. The
  `parsers.ZombieMap` is shared with gogo, so an alias is withdrawn only when
  its current value is the removed zombie service. (2026-12-01, ticket 37-24:
  the keyword install merges into the shared `mask.SpecialWords` map instead of
  replacing it, a failed parse leaves the previous globals in place, and a
  live finger source that returns nil no longer falls back to the bytes.)

### Fork-owned files

- `pkg/additions.go` — placeholder (package clause plus a comment). The typed
  runtime interfaces (add / remove / replace / reload for each resource kind)
  land here in later tickets. They are fork-owned files, not edits to upstream
  files.
- `pkg/additions_ports.go` — the port-preset instance layer:
  `SetInstancePortPresets` / `AddInstancePortPreset` /
  `RemoveInstancePortPreset` / `InstancePortPresets`, plus
  `mergeInstancePortPresets`, which `LoadPorts` calls with the parsed
  built-ins. The global it rebuilds is `fingers/resources.PrePort`; the name
  is the preset name, matched case-insensitively.
- `pkg/layers.go` — the instance rule and keyword layers: `SetInstanceRules`
  / `AddInstanceRule` / `RemoveInstanceRule` / `InstanceRules` and the same
  four for keywords, the built-in snapshots and the reload hooks the loader
  calls. A rule name is the resource key (file name without `.rule`); a
  keyword name is the key itself (`common_pwd`, `top10_user`, ...). Values are
  copied on write and on read, and a removed entry restores the built-in of
  the same name.
- `pkg/live.go` — the live sources: `SetLiveFingers` / `SetLiveTemplates`
  (called by the SDK wrapper in 4zgears), the accessors `Load` reads, and
  `registerLiveTemplates`, which registers the live `info.zombie` set and
  withdraws what a previous live load registered and the engine no longer
  holds.

## Tests

```sh
git submodule update --init
go test ./...
```

State of the base commit, recorded at fork creation (2026-12-01):

- With the `templates` submodule initialized, `go test ./...` passes on every
  package.
- Without the submodule, `TestNewGeneratorWithRule` and `TestWeakPass` in
  `./core` fail with
  `not found file and not found preset rule,../templates/zombie/rule/weakpass.rule`.
  This is a checkout state, not a code failure; initialize the submodule.

The maintained branch must not add failures: compare its result with the base
commit above.

## Build

```sh
go build ./...
```

The engine and the shell build the module through their `replace`.

## Rule

- Fork = upstream plus pure additions. Logic lives in fork-owned new files.
- An upstream file may carry a registered hook only: at most 20 added lines
  per file, with the edit listed by exact path under "Registered upstream
  files by exact path" (tests, docs and manifests are registered without a
  budget; `go.mod`/`go.sum` lines are accounted line by line).
- Never modify the mirror branch (`origin/master`); all work lands on
  `4z/additions`.
- Keep the exported surface additive: new files may export new types and
  functions; upstream declarations are not changed or removed.
- Before pushing, run the full test command above and compare with the base
  commit's recorded result. Anything new is a regression.
