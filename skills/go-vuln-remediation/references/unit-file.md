# The unit file and the fix ladder

Contents:

- [VUL-20 The unit file](#vul-20-the-unit-file)
- [VUL-17 One unit, one branch](#vul-17-one-unit-one-branch)
- [VUL-18 The fix ladder](#vul-18-the-fix-ladder)
- [VUL-19 Prove the fix](#vul-19-prove-the-fix)
- [VUL-21 Stop at a local branch](#vul-21-stop-at-a-local-branch)
- [Pitfalls](#pitfalls)

## VUL-20 The unit file

`docs/security/units/U-NNNN.md`. Every section exists from the start. An empty section says `pending`, so a resumed session knows where the unit stands.

```markdown
# U-0004 golang.org/x/net v0.35.0 → v0.36.0

Priority: P1 · Due: 2026-12-16 (from first_seen 2026-12-02, policy.md SLA) · Branch: vuln/U-0004-x-net

## Findings
| Advisory | Module | Versions | Location |
|---|---|---|---|
| GO-2025-3503 | golang.org/x/net | v0.35.0 | go.mod |
| GO-2025-3595 | golang.org/x/net | v0.35.0 | go.mod |

## Verdict
Per artifact, record the full release build (`GOOS`, `GOARCH`, `CGO_ENABLED`, `-tags`, `./cmd/<app>`), builder host, `go list -deps` and `govulncheck -show traces` output (`go-vuln-exploitability`).

## Fix
Chosen: step 1, `go get golang.org/x/net@v0.36.0 && go mod tidy`.
Rejected: none needed.
Module diff: `golang.org/x/net` v0.35.0 → v0.36.0, `golang.org/x/text` v0.21.0 → v0.22.0 (required by `golang.org/x/net` v0.36.0). Nothing else.

## Gate
`gofmt -l`, `go vet ./...`, `golangci-lint run`, `go run ./tools/checkrules`, `go test -race ./...`: pass (commit a1b2c3d on the branch).
Rescan: `govulncheck ./...`: both advisories gone. `osv-scanner scan source -L go.mod`: clean.

## Deploy
pending (merged in: -, released in: -)

## Verification
pending (`go-vuln-verify`)
```

## VUL-17 One unit, one branch

Switching branches in one working tree can carry staged, unstaged and untracked files across units. Keep the planning checkout available, record its pending security files, and identify each unit's ledger rows by the full VUL-05 key (`advisory`, `module`, `location`). Use `git worktree list` to find any existing unit worktree. For a new unit, choose a fresh path outside the current checkout and set `base` to the intended default-branch commit:

```sh
git worktree add -b vuln/U-0004-x-net "$path" "$base" &&
git -C "$path" status --short --branch --untracked-files=all
```

Confirm both commands succeed before editing. A new worktree starts from `$base`, so it lacks uncommitted triage records. Bring over only the matching ledger rows and pending unit or case files from the planning checkout, starting from the existing ledger or its header for a new one while preserving every other base row. Reconcile a resumed worktree against its own pending edits first. If records cannot be separated cleanly, stop before editing.

Set only this unit's rows to `in-progress` and run `check-ledger.sh` inside the worktree. Inspect `git diff "$base" --` and `git status --short --untracked-files=all` before handoff. Leave uncommitted work in its worktree. For a combined report, merge each worktree's own rows back into the planning ledger by key after confirming no concurrent edits; never overwrite a whole ledger or stage unrelated files.

**Bad**: the branch for U-0004 also runs `go get -u ./...` (40 modules move in `go.mod` and `go.sum`), reformats two unrelated packages and renames a helper "while we're here". A reviewer cannot tell which diff line fixes the advisory, and a regression cannot be bisected.

**Good**: the branch touches only `go.mod`, `go.sum`, `docs/security/ledger.tsv` and `docs/security/units/U-0004.md`, and the diff matches the unit file's Fix section line by line.

## VUL-18 The fix ladder

| Step | When it works | Skill |
|---|---|---|
| 1. Compatible upgrade | a fixed version on the current module path, or a Go `toolchain` point release for stdlib | `go-vuln-upgrade` |
| 2. Parent upgrade | a parent module conflicts with or breaks against the fixed dependency; a newer parent allows it | `go-vuln-upgrade` |
| 3. Major / minor bump | the fix lives on a new `/vN` module path, a breaking `v0.x` line or a new Go minor series | `go-vuln-upgrade` |
| 4. Scope reduction | no release has the fix, or it is blocked; the vulnerable package can leave the build | `go-vuln-scope-reduction` |
| 5. Own-code mitigation | the package must stay; workspace code rejects the exploit input before it reaches the package | `go-vuln-scope-reduction`, `go-vuln-code` |
| 6. `replace` directive | none of the above, and the user agrees to maintain a pinned fork | `go-vuln-upgrade` |

**Bad**

```markdown
## Fix
Added `replace github.com/acme/parser => ../local-parser` in `go.mod`.
```

**Good**

```markdown
## Fix
Chosen: step 1, `go get golang.org/x/net@v0.36.0 && go mod tidy` (fixes GO-2025-3503 and GO-2025-3595).
Rejected: none needed. Steps 2 to 6 not tried.
```

When earlier steps fail, record why each failed: "Step 1: `go get example.com/xml@v1.4.2` fails tests in parent `example.com/soap v0.9.0`. Step 2: no `example.com/soap` release supports `xml v1.4.2`. Step 4: `example.com/soap` is required by `cmd/worker` and has no build tag excluding `xml`. Moving to `go-vuln-case`."

## VUL-19 Prove the fix

For a dependency or stdlib fix, run every reporting scanner plus `govulncheck ./...` and the full Go gate from the module root of the unit worktree:

```sh
test -z "$(gofmt -l .)"
go vet ./...
golangci-lint run
go run ./tools/checkrules
go test -race ./...
govulncheck ./...
osv-scanner scan source -L go.mod   # when osv-scanner is configured
```

Never run the gate from a subdirectory like `cmd/api` alone — a change in `internal/orders` or `go.mod` can break `cmd/worker`, `cmd/cli` or `cmd/desktop`. Copy the relevant output lines into the Gate section: the advisory IDs gone, zero new advisories and a green gate across `./...`.

For an own-code fix, the regression test (`go-vuln-code`'s VUL-33) must fail against the unfixed code and pass with the fix on the unit branch. Record test name, source revision and pass/fail result for every occurrence after variant triage (VUL-34). A passing test for one path does not prove another path.

**Bad**: "Ran `go build ./cmd/api` and it compiled. Marked fixed."

**Good**: "`govulncheck ./...` and `osv-scanner scan source -L go.mod` on `vuln/U-0004-x-net`: GO-2025-3503 and GO-2025-3595 no longer appear, and no new advisory appears. Module-wide Go gate (`gofmt`, `go vet`, `golangci-lint`, `checkrules`, `go test -race ./...`): pass. Rows stay `in-progress`, moving to `fixed-pending-deploy` after the user merges."

## VUL-21 Stop at a local branch

The unit's final message is a report, not a remote action:

**Bad**: "Fixed U-0004. I pushed `vuln/U-0004-x-net`, opened PR #42 and enabled auto-merge."

**Good**: "U-0004 is ready on local branch `vuln/U-0004-x-net` (worktree `/tmp/worktrees/u-0004`): two `go.mod` entries updated, module-wide Go gate passes, `govulncheck ./...` is clean. Unit file: `docs/security/units/U-0004.md`. Next steps are yours: push and open a pull request. After deployment, ask me to verify it (`go-vuln-verify`)."

If the user asks to push or open a PR, execute only that requested step. Authorizing a push never authorizes merging or deploying.

## Pitfalls

- Marking rows `fixed` when the local branch is green (`go-vuln-verify`'s VUL-30: only the deployed artifact proves it).
- Jumping to a `replace` directive because it is fast (VUL-18, VUL-24).
- Writing the unit file from memory at the end, omitting rejected steps and exact commands (VUL-20).
- Running the gate inside `cmd/api` and missing formatting or test errors in `internal/worker` or `cmd/worker` (VUL-17, VUL-19).
- Mixing two units in one branch because they touch the same module; merge units first (`go-vuln-prioritization`'s VUL-12).
