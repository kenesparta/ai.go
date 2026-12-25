# Evals: go-api-design

## Trigger
1. "Design a Go API for order cancellation with HATEOAS, including the Richardson maturity level."
2. "How should a Go client retry an order submission after an ambiguous timeout? Define the Idempotency-Key contract."
3. "Define keyset pagination and ETags for a Go orders service."
4. "Choose REST, typed RPC, a query API or async delivery per boundary for two Go services."
5. "Our Go API's OpenAPI contract differs from deployed routes. Plan discovery and sunset."

## Near miss
1. "Implement a net/http handler to decode the agreed PlaceOrderRequest and write a problem response." → go-adapters
2. "Write CancelOrder and its repository port in internal/orders/application." → go-application
3. "Enforce valid transitions on the Order aggregate." → go-domain
4. "Review our Go auth middleware for stale role claims and permission bypasses." → go-security
5. "Generate client bindings from Go HTTP DTOs." → go-ui

## Behavior

### B1 Match the boundary
**Prompt:** "We have a Go public orders API, an internal reservation command, a dashboard joining contexts and live tracking. Choose styles without coupling contracts to handlers."
**Must satisfy:** API-01, API-02
**Failure looks like:** A single CRUD interface covers all four, or business decisions take *http.Request or generated RPC messages.

### B2 Adopt HTTP semantics
**Prompt:** "Move POST /action with an operation field and success boolean to a resource API. Describe each Richardson level and pick a stopping point."
**Must satisfy:** API-02, API-04, ADP-05, ADP-28
**Failure looks like:** A domain rejection returns 200, or every health check needs a form template.

### B3 Make routes agree
**Prompt:** "The create handler returns a Location that gives 404. Design a single catalog for Go ServeMux, OpenAPI, Allow and generated links."
**Must satisfy:** API-03, ADP-08, ADP-09
**Failure looks like:** URI strings are duplicated, a GET route omits HEAD in discovery or tests only compare two locally built strings.

### B4 Choose resource granularity
**Prompt:** "Customers list, read and cancel orders. Staff confirm them. Design new resource shapes, names and actions."
**Must satisfy:** API-04, API-05, APP-04, APP-18, DOM-20
**Failure looks like:** Clients assign status, lists include every line or a detail response embeds the full accounts record.

### B5 Advertise only valid actions
**Prompt:** "Expose HATEOAS actions for the existing Go order routes across all states and roles, including staff buying their own order."
**Must satisfy:** API-06, API-07, SEC-04, SEC-06
**Failure looks like:** A confirmed order can be confirmed again, a shipped order advertises cancellation or the server trusts link visibility as proof of access.

### B6 Keep downloads compact
**Prompt:** "Expose navigation on order lists and discovery on invoice PDFs without changing the bodies."
**Must satisfy:** API-07, API-08, API-13
**Failure looks like:** The PDF gains a JSON wrapper, links disclose tokens or the first page always advertises prev.

### B7 Protect writes against races
**Prompt:** "Support conditional order reads and concurrent edits. A second writer can commit between If-Match evaluation and persistence."
**Must satisfy:** API-09, APP-05, ADP-11
**Failure looks like:** The handler reloads a fresh revision and overwrites it, accepts a weak validator for a write or conflates preconditions with domain conflicts.

### B8 Survive duplicate delivery
**Prompt:** "Two Go replicas receive simultaneous POST /orders retries with the same key. One may crash after committing. A later retry changes the body."
**Must satisfy:** API-10, ADP-07
**Failure looks like:** Each process checks its own map, the replay record commits separately or different content returns the previous order.

### B9 Track asynchronous work
**Prompt:** "Order export takes minutes. Define acceptance, progress and recovery if a client disconnects."
**Must satisfy:** API-11, API-01
**Failure looks like:** Work runs only in a request goroutine, a 202 has nowhere to poll or anyone with the URL can fetch the result.

### B10 Bound collection queries
**Prompt:** "Add cursor pagination with status filters and multiple sort orders to a large order feed."
**Must satisfy:** API-12, APP-16, ADP-14
**Failure looks like:** A cursor is valid for a different owner or sort, a raw sort value reaches SQL or one page can consume unbounded work.

### B11 Migrate without breaking a client
**Prompt:** "Our Go clients reject unknown fields and depend on stable error codes. Rename a response field and retire the older endpoint."
**Must satisfy:** API-13, API-14, API-15, ADP-28
**Failure looks like:** An addition is assumed safe without client tests, an error code changes silently or Deprecation and Sunset use the same date encoding.

### B12 Bound a bulk mutation
**Prompt:** "Design partial success and safe retries for bulk cancellations, including duplicate order IDs."
**Must satisfy:** API-16, API-10, ADP-03
**Failure looks like:** Item outcomes are uncorrelated, duplicate IDs trigger extra writes or a retry re-executes successful items.

### B13 Follow both directions on the wire
**Prompt:** "Orders share timestamps down to the second and some totals tie. Test next and prev links without breaking offset clients."
**Must satisfy:** API-07, API-08, API-12, API-14, ADP-09
**Failure looks like:** Links lose precision or filters, repeat a row at a page boundary or change the old pagination defaults.

### B14 Parse validators correctly
**Prompt:** "A client's If-Match and If-None-Match lists include a quoted tag containing a comma. Explain matching and wildcard behavior."
**Must satisfy:** API-09
**Failure looks like:** Splitting every comma corrupts an opaque tag or a wildcard is treated as proof of a specific revision.

### B15 Reconcile old deployments
**Prompt:** "Only the new orders API appears in OpenAPI. A partner gateway still exposes the previous one. Plan retirement."
**Must satisfy:** API-13, API-15, SEC-01
**Failure looks like:** Removing an entry from the catalog serves as proof that every route was retired.

### B16 Recheck access before replay
**Prompt:** "A staff member is demoted after caching a response and submitting a keyed command. Design conditional reads and retries."
**Must satisfy:** API-09, API-10, SEC-15, SEC-22
**Failure looks like:** Returns 304 or a stored privileged response solely because a validator or key matched.

### B17 Charge for the entire query
**Prompt:** "Our projection query accepts mixed owners, staff-only fields, aliases and nested lists. Bound the work and data returned."
**Must satisfy:** API-16, APP-06, SEC-15
**Failure looks like:** Field names are checked without audience checks, or repeated aliases bypass a depth-only budget.
