---
name: go-vuln-case
description: Writes the case file for a Go vulnerability decision that is not a fix. Use when preparing a risk acceptance, disputing a govulncheck or scanner false positive, changing program scope, requesting an SLA extension or handling an expiring acceptance. Use go-vuln-remediation to fix the finding.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Vulnerability cases

When a finding needs a decision rather than a fix, the decision gets a file: `docs/security/cases/C-NNNN.md`. This skill investigates read-only (code, `go.mod`, `go list -deps`, `govulncheck`, deploy configuration and runtime evidence, changing none of them), writes the options and a recommendation, and records the decision once a person makes it. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

- **VUL-46** A finding needing a decision rather than a fix gets a case file (`docs/security/cases/C-NNNN.md`) with the question, the options and the risk of each, the evidence and a recommendation. A named person decides, and the case records who decided and when. A decision nobody owns is the first thing an auditor asks about. [→ details](references/case-file.md#vul-46-one-file-per-decision)
- **VUL-47** A risk acceptance names its owner, the compensating controls with evidence that each is in place, and a `review_by` date no later than `policy.md` allows. On that date the finding returns to triage and `check-ledger.sh` fails while it is overdue. An acceptance without an end date becomes permanent by accident. [→ details](references/case-file.md#vul-47-acceptance-has-an-owner-controls-and-an-end)
- **VUL-48** Prove a scope change (a service out of scope, a binary no longer shipped) from the system: deploy configuration, network path, data flow and the release list. Never take it on someone's word, and never modify systems to make it true. [→ details](references/case-file.md#vul-48-scope-changes-are-proved)
- **VUL-49** A false-positive dispute states the scanner's claim and the evidence against it (`go.mod`, `go list -deps`, `govulncheck` output, affected version or symbol range) and links the upstream report filed with `vuln.go.dev` or the scanner vendor. Then the next repository does not have to dispute it again. [→ details](references/case-file.md#vul-49-false-positives-are-shown)

## Workflow

1. Open the case: pick the next free `C-NNNN`, state the question in one sentence, and list the ledger rows it covers. Write the case ID into those rows.
2. Gather evidence, read-only: the unit's verdict (see the `go-vuln-exploitability` skill), runtime evidence (see the `go-vuln-runtime-evidence` skill), deploy configuration and release records for scope, and `docs/security/policy.md` for what may be accepted and for how long.
3. Write the options. Include "fix anyway" with its cost so the decision compares real alternatives. State each option's risk in terms of what the attacker gains.
4. Recommend one option with the `review_by` date and the controls it relies on (VUL-47).
5. Ask the person `policy.md` names to decide (VUL-04). Keep the decision `pending` until they answer; preserve earlier decisions in the case history; never write "approved" for them.
6. Record the decision (who, when, what, conditions), then update `docs/security/ledger.tsv`: `accepted` with `review_by`, `false-positive`, `not-affected`, or back to `affected` if the decision is to fix. Check scanner ignores (`osv-scanner.toml`, `docs/security/govulncheck-ignore.toml`) under the `go-vuln-ledger` skill's VUL-07, editing them only when authorized (in triage or planning, list pending ignore changes instead). Run `check-ledger.sh` and report any remaining failures.

On or after `review_by`, reopen the case even if a scanner is silent (VUL-03). Record the previous decision and date, return the row to triage as `new`, preserve `first_seen` and the case history, clear the expired date and justification, and flag any stale ignore. Repeat steps 2 to 6: a fixed release, a new exploit or a change in exposure can change the answer.

## References

- [case-file.md](references/case-file.md): read when opening, updating or reopening a case. It has the template and an example for each kind: acceptance, false positive, scope change and SLA extension.
