---
name: go-vuln-runtime-evidence
description: Gathers read-only runtime evidence for a Go vulnerability. Use when searching slog logs, OpenTelemetry traces or metrics to learn whether a vulnerable path is reached, fed attacker input or exploited, and recording queries as evidence. Use go-vuln-exploitability for build-graph reachability.
license: MIT
metadata:
  author: kenesparta
  version: "1.0.0"
---

# Runtime evidence

Answers questions that source code and the build graph cannot: does production call the vulnerable path, with what input, and has anyone exploited it? It works with whatever observability the Go service already emits (`log/slog` structured logs, OpenTelemetry traces, Prometheus/CloudWatch/Datadog metrics, upstream provider access logs) with read-only access, and writes the record into a unit or case file. Precedence: the shared conventions, then this skill, then `go-best-practices`. In an existing project the code is the source of truth for patterns (naming, layout) and this skill for rules.

## Rules

- **VUL-42** Investigations only read logs, traces and metrics. Never change retention, sampling, log levels, alerts, configuration or data, and never replay a request against production to see what it does. When better evidence needs a change, propose it for a person to approve. [→ details](references/queries.md#vul-42-read-only)
- **VUL-43** Each query answers one question (is the path reached? with attacker-controlled input? exploited?) over a stated time window and service, keeping the query text, window, source and result count. A conclusion without its query is an opinion. [→ details](references/queries.md#vul-43-one-question-per-query-recorded)
- **VUL-44** No hits proves nothing beyond the source's retention and coverage. Record both, and open a unit to add observability for a blind path rather than claiming "not exploited". [→ details](references/queries.md#vul-44-silence-is-bounded)
- **VUL-45** Evidence holds request IDs, counts and timestamps, never request bodies, tokens, emails or other personal data (SEC-14). Unit and case files are committed and read by more people than production logs are.

## Workflow

1. Take the question from the unit or case: which advisory or finding, which function or route, which artifact (`cmd/<app>`) and environment.
2. Map the code path to signals: the access-log middleware (`log/slog` method, path without query string, status, latency, request ID; ADP-25), OpenTelemetry spans (`tracer.Start` names and span attributes), Prometheus/CloudWatch/Datadog metrics, or upstream provider logs. Read the Go code to confirm exact attribute, span and metric names; never guess them.
3. Ask, in order: reached? (VUL-43) If reached, with input an attacker controls? If so, any sign of exploitation: error spikes, recovered panics, oversized requests (413/422), unusual callers?
4. Run each query with read-only access. Record it in the file's **Runtime evidence** section using the template in [queries.md](references/queries.md).
5. State the bounds (VUL-44): retention, sampling rate and what is not logged or traced. Propose a unit for any missing signal.
6. Hand the result back to the `go-vuln-exploitability` skill for a verdict, or to the `go-vuln-case` skill for a decision. Signs of active exploitation go to the user at once before you write anything else: that is an incident, not triage.

## References

- [queries.md](references/queries.md): read when planning queries, recording evidence or judging what an empty result means. It has the record template and query sketches for `slog` logs, OpenTelemetry traces and metrics.
