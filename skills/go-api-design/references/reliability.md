# Reliable order operations

## API-09 Preserve the checked revision

**Bad** — A handler compares a bare revision to one header string before checking the caller. After a match, it passes just the order ID and the use case loads a newer revision to overwrite.

**Good** — Authenticate, authorize and perform the normal checks first. A non-owner still gets 404. Generate a quoted opaque validator for the selected target and representation, including revision, visible fields, action links, schema and content coding when these can change the result. A strong validator must change when the representation bytes change. Set `Vary` for negotiated request headers.

| Condition after access checks | Contract |
|---|---|
| GET or HEAD, matching `If-None-Match` | Weak comparison, 304 without a body, applicable ETag, Vary and cache policy |
| GET, no match | 200 with authorized representation and current validator |
| Write requiring `If-Match`, absent header | 428 with resubmission instructions and `Cache-Control: no-store` |
| Write, no strong match | 412, no write |
| Write, strong match | Pass that revision to the conditional update. A concurrent change invalidating the precondition yields 412. Independent lifecycle conflicts remain 409. |

For private cacheable views use `Cache-Control: private, no-cache` to require revalidation. Choose `no-store` for material that must never be retained. Recompute the selected representation after a role change.

Parse the list grammar across all `Header.Values`. A comma inside a quoted opaque tag is data. Compare whole opaque values. A weak tag can never satisfy `If-Match`. A wildcard tests existence only. Explicitly require a concrete strong tag on endpoints that need a particular revision. If both fields are present, evaluate `If-Match` first. A matching `If-None-Match` on an unsafe method gives 412.

A validator from `GET /orders/{id}` concerns the order. A POST to a different target such as `/orders/{id}/cancel` needs its own precondition design. To guard the parent on such an action, define a separate expected order revision in the intent contract and carry it through the command. The model's current cancel command has no client revision.

## API-10 Make retries safe

**Bad** — Each Go process remembers successful keys in a map after inserting an order. A lost response or simultaneous call through a second process creates another order.

**Good** — For a retryable `POST /orders`, publish a key syntax, byte cap, replay horizon and outcome for requests that arrive while work is pending. Require exactly one valid key. Keep it stable across retries of one intent.

1. Build the scope from verified tenant and caller, method, concrete canonical target including version and key. Fingerprint the validated intent with all effect-changing inputs, including explicit defaults. Exclude server-generated IDs and timestamps.
2. Have one write port atomically claim the unique scope, insert the order and any outbox rows, and store the fingerprint and minimal result. A concurrent loser waits for a bounded interval or receives a documented in-progress response. It never runs a second mutation.
3. On retry, check current access to the operation and result. For matching input return the saved result, including the original ID and Location, within the current audience's permissions. For different input use the contract's 409 and stable mismatch code.
4. Bound retention and storage. After expiry, reconcile uncertain writes before resubmitting. For external effects use a durable outbox and downstream deduplication. A local transaction alone cannot promise one remote delivery.

Test concurrent duplicates, a crash after commit, changed input, another owner, revoked access and expiry. Count stored orders and outbox records as well as comparing HTTP responses.

## API-11 Track durable work

**Bad** — Spawn a goroutine using the HTTP request context and return success. Once the handler returns, cancellation can interrupt the job.

**Good** — A proposed order export accepts work only after persisting a job and reliable enqueue intent. Return 202 with `Location` identifying an owner-scoped status resource and `Retry-After` specifying a polling interval. A duplicate submission within the retention window returns the same operation.

Expose pending and running states followed by succeeded with a scoped download link or failed with a stable, safe code. Define status retention and result expiry. A worker uses its own bounded context and idempotent processing. On reconnect, a client can read status again. For streaming use event IDs with `Last-Event-ID` and a resync path for expired history. For signed webhooks specify duplicate delivery and a bounded retry policy.

## API-12 Page without losing ties

**Bad** — The cursor contains only a rounded placement time and an unvalidated sort string. Clients may switch owner, filter or sort midway.

**Good** — Keep the existing offset contract for small lists (`sharedkernel.NewPageRequest`, default 50, maximum 100). For an ordered feed use a separate cursor mode. Reject mixed offset and cursor inputs, cap encoded length before decoding, and parse status and sort through closed Go types.

- For descending placement time, sort by `(placed_at, id)` descending and resume strictly below the last emitted tuple at storage precision. For previous, use the first tuple, invert comparison and order, then reverse the selected rows. For a total sort use the matching total key and ID with a defined currency scope.
- Fetch one extra row to prove continuation. Build the next cursor from the last returned row, excluding the extra row. If the contract promises a total, read it from the same snapshot as this page.
- Use an opaque token backed by bounded server state or an integrity-protected encoding. Bind it to the caller, tenant, normalized filters, sort, direction and expiry. Repeat authorization and owner filters on each page.
- Keysets alone cannot freeze mutable sort keys. Use a stable snapshot for exact exports. Test ties, inserts, expired cursors, changed filters and round trips through actual links.

## API-16 Bound the whole request

**Bad** — One authenticated batch accepts arbitrary order IDs and field names. A depth limit overlooks thousands of sibling selections.

**Good** — Reject oversize bodies, record counts, duplicate correlation keys and disallowed duplicate IDs before I/O. Authorize each order and field separately. Map public fields through a typed allowlist to audience-specific projections. A scoped-out ID gets the same result as an absent one.

For partial cancellation, associate each caller correlation key with its own outcome and a stable per-item retry identity. A retry of one failed item must leave committed siblings untouched. For all-or-nothing semantics use one atomic port and document rollback. Bound expanded lists, repeated aliases, depth, estimated total work, response bytes, concurrency and deadline. Reject over-budget requests before expensive work.
