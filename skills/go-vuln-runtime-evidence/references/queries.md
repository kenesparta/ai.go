# Queries and records

Contents:

- [Signals in a Go service](#signals-in-a-go-service)
- [VUL-42 Read-only](#vul-42-read-only)
- [VUL-43 One question per query, recorded](#vul-43-one-question-per-query-recorded)
- [VUL-44 Silence is bounded](#vul-44-silence-is-bounded)
- [Record template](#record-template)
- [Pitfalls](#pitfalls)

## Signals in a Go service

| Signal | Where it comes from | Answers |
|---|---|---|
| Access log line per request | Outermost `log/slog` middleware (ADP-25): `method`, `path` (no query string), `status`, `latency`, `request_id` | Is the route called? How often, with which statuses? |
| OpenTelemetry spans | `otel.Tracer(...).Start(ctx, "<span-name>")` and span attributes exported to the APM | Is the function called? With which recorded attributes? |
| Error and panic events | `slog.ErrorContext`, panic-recovery middleware logs, APM error tracker | Did the vulnerable path fail in the way the exploit causes? |
| Metrics | Prometheus, CloudWatch or Datadog request counters, body-size histograms and outbound call counters | Volume and shape over longer retention than logs |
| Provider access logs | A third-party API's key usage log | Was a leaked key used, and from where? |

Read the Go source for exact `slog` attribute keys, OpenTelemetry span names and metric labels. Never assume a field is logged without checking the call site.

## VUL-42 Read-only

**Bad**: "No request bodies in the `slog` logs, so I changed the API log level to `DEBUG` for a day and replayed the exploit payload against production to see whether it triggers."

**Good**: "The `slog` access logs do not record request bodies, so this source cannot show whether the exploit payload arrived. Proposed U-0011: emit a `body_bytes` attribute on `POST /orders` (see the `go-adapters` skill). It waits for a person's approval and a normal deploy."

## VUL-43 One question per query, recorded

Sketches. Adapt them to the log, trace or metrics query language in use (CloudWatch Logs Insights, Datadog, Loki, PromQL), and keep the exact query text you ran:

```text
Reached?    logs:   service="api" method="POST" path="/carrier-webhooks" | stats count by status   window 30d
            traces: service="api" span.name="outbound.SendTrackingWebhook" | count                 window 30d
Attacker    logs:   service="api" path="/carrier-webhooks" status>=200 status<300 | stats count by caller_role
input?
Exploited?  logs:   service="api" level="ERROR" component="outbound" | stats count by code         window = retention
            metrics: sum by (dest_class) (increase(outbound_requests_total{dest_class!="public"}[30d]))
```

**Bad**: "Checked CloudWatch and Datadog; the endpoint is rarely used and nothing suspicious happened."

**Good**

```markdown
| Q | Source | Query | Window | Result |
|---|---|---|---|---|
| Reached? | prod logs (`cmd/api`) | `service="api" method="POST" path="/carrier-webhooks" \| stats count by status` | 2026-11-19 to 2026-12-19 | 41 requests: 38x201, 3x422 |
| By whom? | prod logs (`cmd/api`) | `service="api" method="POST" path="/carrier-webhooks" \| stats count by caller_role` | same | 41x staff |
```

## VUL-44 Silence is bounded

An empty result covers only the retention window, sampling rate and paths that actually emit telemetry:

**Bad**: "No `slog` error logs mention `internal/api/manifest`, so it was never exploited."

**Good**: "No `ERROR` events from `internal/api/manifest` in the 14 days of log retention (2026-12-05 to 2026-12-19). `ReadManifest` logs nothing on success and request bodies are not retained, so an exploit that did not error leaves no trace here. Evidence of non-exploitation: none beyond those 14 days, errors only. Proposed U-0012: add an OpenTelemetry span with record count and outcome on `ReadManifest`."

## Record template

The **Runtime evidence** section of a unit or case file:

```markdown
## Runtime evidence
Question: <reached | attacker input | exploited> for <function or route> in <artifact>, <environment>
Sources: <source> (retention <n days>, sampling <rate or none>, records <fields>)

| Q | Source | Query | Window | Result |
|---|---|---|---|---|

Bounds: <what these sources cannot show>
Proposed signals: <U-NNNN, or none>
Collected by: <agent or person>, <date>, read-only access
```

Copy request IDs, counts and timestamps. Never copy request bodies, headers, tokens or user identifiers (VUL-45).

## Pitfalls

- Turning on debug logging or changing trace sampling "just for a day" (VUL-42).
- Recording a conclusion with no query text, or stating a window longer than retention (VUL-43).
- Writing "not exploited" from zero hits on a path that logs nothing or samples at 1% (VUL-44).
- Pasting raw `slog` lines containing emails, customer IPs or bearer tokens into the case file (VUL-45).
- Investigating quietly after seeing signs of active exploitation; notify the user immediately.
