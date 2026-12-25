---
name: go-github-workflow
description: Configures and audits GitHub delivery for Go repositories. Use when setting up PR templates, Actions, Dependabot, branch or tag rulesets, release environments, signed Go binaries, immutable releases or OWASP CI/CD reviews. Use go-security for application reviews.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# GitHub workflows for Go repositories

Follow a Go change from issue through the tested commit to published bytes. Shared conventions take precedence, then this skill, then `go-best-practices`. In an existing project, follow the code for naming and layout, this skill for rules and any stricter repository or organization policy.

## Rules

- **GIT-01** Verify the upstream, scope and authority first. Keep audits read-only. Record verified, missing and unknown controls separately. A failed read proves nothing about protection.
- **GIT-02** Preserve existing checks and templates on adoption. Stage changes on a topic branch and keep a single publisher per release event to prevent duplicate side effects.
- **GIT-03** Run untrusted PR and queue code in isolated read-only jobs without secrets. Pin actions to reviewed full commits and treat contributor metadata as data.
- **GIT-04** Protect the actual default branch with PRs and required checks bound to observed app IDs. Test queue triggers and review requirements before enforcement to avoid blocking merges.
- **GIT-05** Separate authority to create release tags from update and deletion locks with no bypass. Restrict publishing credentials to the protected release environment.
- **GIT-06** Verify the immutable tag object, peeled commit, signatures where required, protected ancestry and successful Go checks for that exact revision. An event filter cannot establish trust.
- **GIT-07** Bind Go artifacts to the approved source and builder. Verify digests and attach assets before publishing an immutable release in an isolated job.
- **GIT-08** Reconcile publication and deployment separately on failure. Never move release tags or rebuild a rollback target from a branch.

## Workflow

1. Inspect the checkout and existing automation first. For an audit, stop after reporting the evidence, risks and proposed fixes. Use `go-vuln-program` for reported Go findings.
2. For adoption, compare files, merge requested changes locally, rehearse failures and preserve current gates. The baseline Go gate comes from `go-project` (PRJ-12), invoked for scaffolding only on explicit request.
3. For protection, compare the agreed policy with live settings, then verify each authorized change by reading it back. Resolve gaps before activating a publisher.
4. Apply existing authority only to the requested target and effect. Local preparation does not authorize pushing, changing server settings, publishing or deploying. Check downstream effects before a tag push. Stop affected writes on conflicting evidence.
5. Report changed files, retained differences, tests and skips, effective remote settings, and separate evidence for CI, release and deployment.

## References

- [Adoption](references/adoption.md) covers branch and commit conventions, issue and PR templates, Go checks and Dependabot.
- [Protection](references/protection.md) covers GitHub settings, standard and hardened profiles, and the [offline Go ruleset helper](scripts/rulesets.go).
- [Release](references/release.md) covers Go module tags, binary provenance, immutable publication and recovery.
- [CI/CD review](references/review.md) maps OWASP risks to evidence from a Go delivery pipeline.
