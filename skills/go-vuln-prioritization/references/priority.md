# Priority, deadlines and units

Contents:

- [Exposure classes](#exposure-classes)
- [The matrix](#the-matrix)
- [VUL-10 Priority from verdict, exposure and exploitation](#vul-10-priority-from-verdict-exposure-and-exploitation)
- [VUL-11 Deadlines come from the policy](#vul-11-deadlines-come-from-the-policy)
- [VUL-12 Units follow the fix](#vul-12-units-follow-the-fix)
- [Pitfalls](#pitfalls)

## Exposure classes

`docs/security/policy.md` gives every shipped artifact one class. These are the defaults the `go-vuln-onboarding` skill proposes, and the project may rename them:

| Class | Examples |
|---|---|
| `public` | `cmd/api`, webhook receivers, anything reachable from the internet |
| `internal` | `cmd/worker` consuming a private queue, an admin service behind a VPN |
| `client` | `cmd/desktop` (Wails) or `cmd/cli` running on users' machines and reading their files |
| `build` | `tools/checkrules`, `go.mod` `tool` directives, `go generate` generators, test-only packages and CI helpers |

## The matrix

Start from the exploitability verdict (`govulncheck` symbol reachability and input control) and the CVSS vector's attack vector and impact, never its base score alone. Then assign priority:

| Exposure | Affected, known exploitation | Affected, no known exploitation |
|---|---|---|
| `public` | P1 | P2 (P1 if unauthenticated and the impact is remote code execution or data disclosure) |
| `internal` | P2 | P3 |
| `client` | P2 | P3 |
| `build` | P3 | P4 |

- A reachable `stdlib` or `unsafe`/`cgo` memory-unsafety advisory is prioritized with the full matrix above (the `go-vuln-exploitability` skill's VUL-16).
- Retracted (`retract` in `go.mod`) and unmaintained modules without an active exploit become P4 replacement or upgrade units unless `policy.md` sets a tighter deadline (VUL-16).
- A finding with an external compensating control already in place (a WAF rule, a config guard not verified as an inline mitigation) keeps its priority. Accepting or narrowing the risk belongs in a `go-vuln-case` case file, not a lower priority.

## VUL-10 Priority from verdict, exposure and exploitation

Check every exposed release until deployment is verified across every environment. For example, a new exploitation report can raise `cmd/api` from P2 to P1 while one region still runs the older binary. Keep the row `fixed-pending-deploy`, recompute its deadline from the original `first_seen` and update the unit's highest priority and earliest deadline.

**Bad**

```text
P1  GO-2026-4190  CVSS 9.8  module used only by tools/checkrules and *_test.go
P3  GO-2025-3595  CVSS 6.5  golang.org/x/net symbol called in cmd/api; public exploit
```

**Good**

```text
P1  GO-2025-3595  golang.org/x/net  affected (symbol reached in cmd/api)  public  public exploit  due 2026-12-16
P4  GO-2026-4190  -                 affected on build host only (tools/checkrules), no known exploitation
```

The `go-vuln-exploitability` skill confirmed the test/tool dependency is absent from `cmd/api`, `cmd/worker`, `cmd/cli` and `cmd/desktop` binaries, so its `build` exposure sets the priority.

## VUL-11 Deadlines come from the policy

The policy's SLA table, as the `go-vuln-onboarding` skill writes it, with the numbers decided by a person:

```markdown
## SLA
| Priority | Fix deployed within | Source |
|---|---|---|
| P1 | <days, decided by the security owner> | <internal policy, PCI DSS 6.3.3, a customer contract> |
| P2 | | |
| P3 | | |
| P4 | | |
```

**Bad**: the table is empty, so the agent writes "P1: 7 days, P2: 30 days" from general practice and counts from today.

**Good**: "`docs/security/policy.md` has no SLA numbers. I set priorities without deadlines. Which day counts should P1 to P4 use, and what policy or contract do they come from? Deadlines will count from each row's `first_seen`. U-0004's oldest finding was first seen on 2026-12-02."

## VUL-12 Units follow the fix

A unit is the smallest change that can be tested and deployed alone. Advisories closed by the same `go get` upgrade or Go toolchain point release belong in one unit, across every `go.mod` it touches when those modules ship together. A unit that would mix a dependency bump with an own-code fix is two units.

**Bad**: seven units: three `golang.org/x/net` advisories in `go.mod`, the same three in `tools/go.mod`, plus a `golang.org/x/text` advisory fixed by the same bump.

**Good**: one unit when both modules ship together.

```text
U-0004  P1  golang.org/x/net v0.36.0 -> v0.38.0 (also brings golang.org/x/text to v0.23.0)
        GO-2025-3595, GO-2025-3487, GO-2025-3420, GO-2025-3511
        locations: go.mod, tools/go.mod
```

When two modules deploy on separate release trains (for example `cmd/api` and an independent `cmd/desktop` module), split them into separate units, each carrying its own artifact's priority.

## Pitfalls

- Sorting by CVSS base score and calling it triage (VUL-10).
- Lowering priority because a `go get` bump "is easy". Effort orders work within a priority, never the priority itself.
- Counting deadlines from triage day or resetting them when replanning a unit (VUL-11, and the `go-vuln-ledger` skill's VUL-08).
- Opening one unit per advisory so the same `go get` lands in four conflicting branches (VUL-12).
- Bundling every open finding into one mega-unit so one blocked upgrade stalls P1 fixes.
