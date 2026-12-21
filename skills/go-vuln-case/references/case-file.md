# Case files

Contents:

- [Template](#template)
- [VUL-46 One file per decision](#vul-46-one-file-per-decision)
- [VUL-47 Acceptance has an owner, controls and an end](#vul-47-acceptance-has-an-owner-controls-and-an-end)
- [VUL-48 Scope changes are proved](#vul-48-scope-changes-are-proved)
- [VUL-49 False positives are shown](#vul-49-false-positives-are-shown)
- [SLA extensions](#sla-extensions)
- [Pitfalls](#pitfalls)

## Template

`docs/security/cases/C-NNNN.md`:

```markdown
# C-0002 Accept GO-2025-3503 until upstream SDK drops affected module

Kind: risk acceptance · Opened: 2026-12-10 · Rows: GO-2025-3503 / golang.org/x/crypto / go.mod

## Question
One sentence a person can answer.

## Evidence
Verdict, commands and output (`govulncheck`, `go list -deps`), runtime evidence, policy references. Link the unit file.

## Options
| Option | Risk if chosen | Cost |
|---|---|---|
| <option> | <remaining risk> | <cost> |

## Recommendation
The option, the controls it relies on, the review date.

## Decision
pending — decider per policy.md: <role>
(When decided: who, date, the option chosen, any conditions.)

## Review
review_by: <date> · On that date: reopen, repeat the evidence, decide again.
```

## VUL-46 One file per decision

**Bad**: a chat message, "no fix released yet; we'll live with it", and the ledger row set to `accepted` by the agent.

**Good**: `C-0002` above, with `## Decision` left `pending` until the person `policy.md` names answers. Then it records: "Accepted by <name>, security owner, 2026-12-12, until 2027-03-01, on condition that HS256 remains the sole configured JWT algorithm."

## VUL-47 Acceptance has an owner, controls and an end

A compensating control counts only with evidence that it is in place, and preferably a test or lint rule that keeps it there.

**Bad**

```markdown
## Recommendation
Accept. Low risk. Compensating controls: we're careful with signing keys.
```

**Good**

```markdown
## Recommendation
Accept until 2027-03-01 (`policy.md` allows 90 days for P3).
Controls:
- Tokens are HS256 only: `auth.TokenKeys.Verify` in `internal/api/auth/auth.go` rejects any `alg != "HS256"` (SEC-10);
  unit tests cover `alg: none` and asymmetric headers, and U-0008 adds an explicit RS256 rejection test.
- No SSH or asymmetric keys are loaded: `rg -n 'x/crypto/ssh|rsa\.PrivateKey' internal cmd` returns nothing; config has no key path.
Exit: upstream SDK releases a version without the affected package, or a patched release lands in `go.mod`.
```

On `review_by`, the row is due and `check-ledger.sh` fails. Reopen the case: check `vuln.go.dev` for a fixed release, recheck every control and exposure, and ask again. Moving the date without that review is not a review.

## VUL-48 Scope changes are proved

**Bad**: "The `cmd/worker` batch exporter is out of scope now," so its findings close.

**Good**

```markdown
## Evidence
- Release list: `cmd/worker`'s last release was 2026-09-30, and deploy configuration on `main` has no worker service
  (`git log -1 --format=%cs -- deploy/worker` shows its removal on 2026-10-02).
- Orchestrator, read-only: no running workload uses the `cmd/worker` image in staging or production.
- `docs/security/policy.md` still lists `cmd/worker` under shipped artifacts. Proposed change: move it to "retired" with the date.
```

The person who owns `policy.md` makes that edit. Its findings then close as `not-affected` (`component_not_present`) citing this case. The investigation only reads deploy configuration and never changes it.

## VUL-49 False positives are shown

**Bad**: "Not our module. False positive."

**Good**

```markdown
## Evidence
- Third-party SCA scanner reports `CVE-2025-44102` against `github.com/example/archive v1.4.3` in `go.mod`.
- `go.mod` and `go list -m github.com/example/archive` confirm `v1.4.3`, which includes the upstream fix commit;
  `go list -deps ./cmd/api | grep archive` shows only `archive/meta`, not the vulnerable `archive/tarball` package.
- `govulncheck -show verbose ./cmd/api` reports `No vulnerabilities found.` because `vuln.go.dev` records fixed `v1.4.3`.
- Upstream: filed scanner DB range correction (`< 1.4.3`, not `<= 1.4.3`) with the scanner vendor (link once filed; or `vuln.go.dev` issue if the Go advisory range is wrong).
```

After the decision, the ledger row becomes `false-positive` citing this case. If scanner ignore edits are authorized, touch only the scanner that misreports the finding (`osv-scanner.toml` or `docs/security/govulncheck-ignore.toml`), confirm the ID cannot hide an open row (VUL-07), and leave other scanners untouched.

## SLA extensions

An extension is an acceptance with a short end. Use the same template: state why the deadline cannot be met (a blocked `/v2` migration, a release freeze), the risk until the new date, the controls in place meanwhile, and the new date. `policy.md` names who may grant one. Keep the finding's original `first_seen` (VUL-08) so reports still reflect its true age.

## Pitfalls

- The agent writes the decision, or names itself as the decider (VUL-46).
- Controls with no code or test evidence, or an acceptance with no `review_by` date (VUL-47).
- "Extending" an expired acceptance by bumping `review_by` without re-checking exposure and fixes (VUL-47).
- Editing deploy configuration to make a scope change true (VUL-48).
- Closing a false positive with no `go.mod` / `go list -deps` / `govulncheck` evidence or upstream report (VUL-49).
