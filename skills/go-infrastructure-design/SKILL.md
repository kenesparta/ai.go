---
name: go-infrastructure-design
description: Designs and reviews production infrastructure for Go workloads. Use when sizing services, testing recovery, comparing AWS, Google Cloud or Azure, or planning infrastructure as code for Go deployments. Use go-system-design for a complete PRD design.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# go-infrastructure-design

Start from a Go workload, deployment evidence or a design decision. A PRD is optional. Produce a review, comparison or change plan within the requested scope. Shared conventions take precedence, then the specific skill, then `go-best-practices`. Follow existing Go code for naming and layout and the skills for rules.

## Rules

- **INF-01** Trace a critical Go journey from caller identity to durable effect and acknowledgment. Label each fact as measured, configured, proposed or unknown so a manifest cannot stand in for a running deployment.
- **INF-02** Budget shared resources for steady load, spikes, release overlap and credible failure. Measure queues and saturation before recommending new replica limits. [→ details](references/limits.md#inf-02-budget-the-whole-fleet)
- **INF-03** Separate recovery time from recoverable data loss. Require restore, replay and user journey evidence before claiming either target. [→ details](references/limits.md#inf-03-prove-recovery)
- **INF-04** Compare the baseline and candidates using identical traffic, resilience, location and cost assumptions. Verify variable provider facts or qualify the choice. [→ details](references/placement.md#inf-04-compare-equal-workloads)
- **INF-05** Identify the writer for each resource, preview the change and plan recovery before transferring ownership. Keep live actions within explicit authorization. [→ details](references/placement.md#inf-05-protect-resource-identity)

## Workflow

1. Identify the decision and what would disqualify an option. Read relevant NFRs and decisions, `go.mod`, startup configuration, image build, manifests and operator commands. Check which Go artifacts actually run, their immutable identities, replica counts, targets, pool limits, timeouts and shutdown behavior. Keep secret values and raw state out of reports (SEC-12, SEC-14).
2. Trace a request through `cmd/api`, its adapters and Postgres. Where work continues in `cmd/worker`, separate acceptance from completion. Include shared identity, routing, DNS, network, queue and storage dependencies where present. Mark trust boundaries, data owners, failure domains and what remains usable when one fails.
3. Calculate the narrowest limit under the relevant scenarios (INF-02). Use `go-performance` to measure uncertain per-process demand. Challenge the proposal with a failed dependency, a partial write and a bad release. Record the observable symptom, recovery owner, stop threshold and evidence needed to resume.
4. For a review, lead with impact, evidence, confidence and the smallest corrective action. For placement, compare only credible candidates (INF-04). For infrastructure as code, add resource order, authorization, preview and recovery (INF-05). Use `go-github-workflow` for release workflow controls.
5. Return the decision and downside, a small topology diagram for multi-component work, operating limits with units and sources, outstanding verifications and a trigger to revisit. Tie each action to its requirement or incident. A design alone authorizes no deployment or cloud changes.

## References

- [limits.md](references/limits.md) works through Go pool sizing, backlog, availability and recovery.
- [placement.md](references/placement.md) covers provider checks and an incremental infrastructure handoff.
