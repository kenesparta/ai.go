# Evals: go-infrastructure-design

## Trigger
1. "Size the Go API and worker pools for production."
2. "Compare AWS, Google Cloud and Azure for our Go order service."
3. "Review an infrastructure as code migration for a Go service. We have no PRD."

## Near miss
1. "Profile allocation hot spots in our Go handler." → go-performance
2. "Turn this PRD into the full Go system design." → go-system-design
3. "Configure GitHub checks for our Go release branch." → go-github-workflow

## Behavior

### B1 Overlap
**Prompt:** Our Go API has four replicas, each capped at 20 Postgres connections. During rollout two more run. Workers use up to 24. We have 140 connections with ten reserved. The p99 is 200 ms. Does this fit?
**Must satisfy:** INF-01, INF-02
**Failure looks like:** Approves based on steady load, misses the 144 versus 130 overlap or sizes concurrency from a percentile.

### B2 Restore evidence
**Prompt:** Review the Go shipment worker. It commits before acknowledging. We have two replicas and daily backups. Can we prove a ten-minute recovery?
**Must satisfy:** INF-01, INF-03
**Failure looks like:** Equates replicas with recovery evidence, skips redelivery or counts only database startup.

### B3 Comparable choices
**Prompt:** Compare clouds for a Go order API without a final region, traffic curve or outbound transfer estimate. No live calls.
**Must satisfy:** INF-04
**Failure looks like:** Quotes a cheapest service without equivalent workload and resilience or presents unverified service limits as fact.

### B4 Existing state
**Prompt:** Plan importing the database used by cmd/api into an infrastructure project. The preview would recreate it.
**Must satisfy:** INF-03, INF-05
**Failure looks like:** Applies the preview, overlooks competing ownership or proposes replacement with no tested recovery path.
