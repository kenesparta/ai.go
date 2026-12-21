---
name: go-vuln-prioritization
description: Prioritizes Go vulnerability findings and groups them into remediation units. Use when ranking advisories by exploitability, exposure and known exploitation, setting SLA deadlines from docs/security/policy.md, or deciding what to fix first. Use go-vuln-exploitability for the verdict itself.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Go vulnerability prioritization

Turns findings still exposed through rollout into priorities, deadlines and remediation units. It runs after the `go-vuln-exploitability` or `go-vuln-code` skill has given a verdict, and before the `go-vuln-remediation` skill fixes anything. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

- **VUL-10** Reassess every exposed finding through deployment verification. Priority comes from three inputs read together: the exploitability verdict (including `govulncheck` symbol reachability), the exposure class of the artifact that ships the code (from `docs/security/policy.md`), and known exploitation (CISA KEV, a public exploit, EPSS). Never use CVSS base score alone. A critical score in a tool only run in CI can matter less than a medium reachable in `cmd/api`. [→ details](references/priority.md#vul-10-priority-from-verdict-exposure-and-exploitation)
- **VUL-11** SLA deadlines come from the table in `docs/security/policy.md`, counted from the row's `first_seen`. When the policy has no table, ask for it and record the answer there. Never invent a number of days, because a deadline is a commitment someone else made. [→ details](references/priority.md#vul-11-deadlines-come-from-the-policy)
- **VUL-12** Group every affected finding into remediation units by fix action. A unit is one change that can be tested and deployed on its own (one `go get` upgrade or Go toolchain bump closing multiple advisories, or one own-code fix), and it takes the highest priority and earliest applicable deadline of its findings. Reuse an assigned unit when the fix matches. Fixing finding by finding repeats the same module bump and lets parts conflict. [→ details](references/priority.md#vul-12-units-follow-the-fix)

## Workflow

1. Read `docs/security/policy.md` (exposure classes, the SLA table) and every `affected`, `in-progress` and `fixed-pending-deploy` row, including assigned findings. Check which builds and environments are still exposed and read their units. If a row is still `new`, send it back for a verdict first.
2. For each row, check known exploitation: CISA KEV, an exploit linked in the `vuln.go.dev` or GHSA advisory, and an EPSS score when the advisory has a CVE. Record what was found in the note, and record when nothing was found.
3. Set the priority with the matrix in [priority.md](references/priority.md), and compute the deadline from the policy (VUL-11). Keep the original `first_seen`, unit and delivery status during reprioritization.
4. Group rows into units (VUL-12). Start from the units that verdicts opened: add findings sharing their fix action, and open a new unit (the next free `U-NNNN`) only for a fix action that has none. Keep each row's own priority and `first_seen`, and set its unit ID. Recompute the unit's highest priority and earliest applicable deadline across all its open findings. Update the header using the `go-vuln-remediation` skill's format. When SLA values are missing, leave deadlines open and ask for them.
5. Run `check-ledger.sh` (see the `go-vuln-ledger` skill) and report the units in priority order with their deadlines.

## References

- [priority.md](references/priority.md): read when setting priorities or deadlines, or splitting findings into units. It has the matrix, exposure classes, the policy's SLA table and unit examples.
