# Placement and infrastructure ownership

## INF-04 Compare equal workloads

For each candidate verify the actual region, quotas, availability options, runtime support, connection path, identity, encryption, networking, scaling and billing against official provider documentation. Cite the relevant pages in the resulting review. Name an unverified fact and how it could change the choice when offline.

| Candidate for the Go API and worker | Questions that can change the choice |
|---|---|
| AWS — ECS, RDS for PostgreSQL, SQS | Which tasks overlap during deployment? Can surviving zones reach the writer? How do visibility deadlines relate to the worker's maximum processing time and message replay? |
| Google Cloud — Cloud Run, Cloud SQL, Pub/Sub | Are instance bounds per service or revision? Can a Go worker run to completion with the selected CPU and acknowledgment model? What happens to open connections during failover? |
| Azure — Container Apps, PostgreSQL, Service Bus | Which revisions can run concurrently? Which settings affect all revisions? Can lock renewal and consumer shutdown finish before message redelivery? |

**Bad**

Choose the lowest listed compute rate for the Go API. Assume workers run for free while the API is idle.

**Good**

Compare the existing platform and proposed placements for the same request mix, worker backlog, rollout overlap, failure margin and recovery objectives. Sum compute including idle capacity, database, storage operations, backups, transfer, routing, logs, support and operational effort over one billing horizon. Show region, currency, assumptions, cost per successful order and sensitivity to traffic and egress. A missing region keeps the price ranking conditional.

## INF-05 Protect resource identity

**Bad**

A generated configuration mentions the existing database, so run the migration despite a replacement in the preview.

**Good**

Build a table of logical address, provider identity, environment, authoritative writer, state boundary, input dependencies, replacement policy and verification. Distinguish the Go image updated by a release from fields owned by infrastructure. Check that a routine release cannot reset scaling or network policy.

1. Inspect the project's pinned tooling and wrappers. Determine whether a preview can call providers, read secrets or lock state. Keep local validation separate from authorized live operations. Redact state, credentials and saved previews.
2. Order changes by dependencies, typically recovery access and state storage, network and identities, data and keys, queues and compute, monitoring and finally traffic. Verify backups and compatibility before routing requests. When a Go migration changes the schema, allow old and new binaries to coexist through the transition.
3. During adoption, compare the new declaration with the existing writer in read-only mode. Check mappings with a no-change fixture and one known difference. Resolve unexpected replacements, unknown reads or competing writers. Record the exact revision, target, inputs and state generation for review.
4. For an authorized transfer freeze the earlier writer, capture a recoverable snapshot, compare again, then enable one scope at a time. After interruption inspect actual operations and state before retrying. Before reverting ownership, freeze the new writer and reconcile intervening changes. Restoring a state file alone cannot reverse cloud operations.
5. Verify the authenticated journey, database identity, alarms, drift and replay. Report which checks actually ran, which apply only to local fixtures and which remain outstanding.
