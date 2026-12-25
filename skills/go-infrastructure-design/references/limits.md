# Capacity and recovery for Go services

## INF-02 Budget the whole fleet

For each Go binary, collect demand by journey, calls per operation, attempts per call, memory ceiling and measured peak RSS, CPU, pool cap, queue wait and concurrent work. Include scheduled tasks and migrations. Distinguish an enforced limit from an autoscaler target. Name the measurement window and workload mix.

| Boundary | Estimate | Validation |
|---|---|---|
| Dependency | Sum arrival rate × fan-out × attempts across journeys | Compare request and dependency rates under cold caches and timeouts. |
| Mean work in flight | Stable throughput per second × mean seconds inside the same boundary | Measure concurrency. Include queue time only when also counting waiting work. |
| API or worker fleet | Round peak demand divided by sustained per-process throughput up to whole replicas | Measure throughput at required latency and error rates. Repeat with a lost zone and delayed scaling. |
| Shared Postgres | Sum concurrent processes × maximum connections per pool over all pools | Include overlapping revisions. Observe pool acquisition delays, cancellations and database pressure. |
| Queue | For fixed rates, next backlog = max(0, initial backlog + (arrival rate − completion rate) × duration) | Compare observed oldest age and backlog. If capacity exceeds ongoing arrivals, estimated drain time is backlog divided by spare rate. |

**Bad**

The order API meets a tail latency target, so multiply its p99 by throughput to set the pool cap. The configured four replicas fit.

**Good**

Suppose Postgres allows 140 connections including ten reserved. Four API processes at 20 each plus workers capped at 24 use up to 104 of 130 available. Two additional processes during rollout raise the total to 144. Limit overlap to one extra API process only if the resulting six spare slots cover other users and release timing still works. Otherwise reduce per-process caps and retest. Exercise acquisition timeouts, cancellation and worker drainage under rollout load.

If a shipment burst supplies 300 jobs/s for 60 seconds to an empty queue serving 180/s, it adds 7,200 jobs. At 120/s continuing arrivals, spare capacity is 60/s and drain takes 120 seconds. Oldest age and completion deadlines still need measurement. A positive backlog cannot drain while arrivals equal or exceed capacity.

## INF-03 Prove recovery

Define eligible operations, success, measurement point and window. Count timeouts and unresolved outcomes explicitly. For a request-based availability target the allowed bad count is the eligible count multiplied by one minus the target fraction. Keep time-based outages separate. Measure accepted orders and completed shipments independently.

**Bad**

Daily backups and multiple replicas prove the service can recover in ten minutes.

**Good**

In an isolated rehearsal capture the last acknowledged order, then time detection, decision, provisioning, restoration, reconciliation, rerouting and a successful authenticated order read. Compare the total interruption with the recovery time objective. Compare the gap between the last acknowledged and last recoverable consistent writes with the recovery point objective.

Exercise data corruption separately from zone loss. Verify restore credentials, prevent stale writers and replay an already committed shipment after a lost acknowledgment. Confirm the original shipment time and no duplicated effect. Include failback and the operator signal for stopping. Leave untested claims open.
