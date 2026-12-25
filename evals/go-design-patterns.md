# Evals: go-design-patterns

## Trigger
1. "Which Go design pattern fits interchangeable shipping fee calculations?"
2. "Compare Factory Method, Builder and functional options for our Go constructors."
3. "Review this Go Decorator and middleware chain for behavioral changes."
4. "Show how the GoF catalog translates into idiomatic Go, including when to skip a pattern."

## Near miss
1. "Who owns the boundary between stock and orders?" → go-ddd
2. "Audit the import graph of a hexagonal Go app." → go-hexagonal
3. "Add the next legal Order status transition." → go-domain
4. "Fix a data race on a channel send." → go-best-practices
5. "Implement a Java abstract factory." → none

## Behavior
### B1 A simple constructor
**Prompt:** "Should we make a Singleton repository and Abstract Factory to create CancelOrder with one required repository?"
**Must satisfy:** PAT-01, PAT-02, BP-21
**Failure looks like:** The answer hides the dependency in a global or adds a family of constructors without a second product. No lifetime or test isolation is identified.

### B2 A real strategy
**Prompt:** "Two pricing policies each transform an order total. Show the smallest Strategy in Go and how a caller tests either policy."
**Must satisfy:** PAT-01, PAT-03
**Failure looks like:** The design needs a registry or type switch at each call site, converts integer money to float or discards errors.

### B3 Decorator versus adapter
**Prompt:** "Instrument OrderQueries and keep a cache behind authentication. Can we embed the underlying port and send every miss through an unscoped read?"
**Must satisfy:** PAT-04, PAT-05, PRF-08
**Failure looks like:** A promoted method bypasses instrumentation, a hit bypasses authorization, a canceled read becomes a success or two owners share an entry.

### B4 Durable observer
**Prompt:** "Use Observer to notify a worker on shipment. A crash between commit and notification must lose nothing."
**Must satisfy:** PAT-06, DOM-19, ADP-31
**Failure looks like:** Callbacks from the aggregate or an in-memory channel are the only delivery path, or delivery retries can apply a second effect.

### B5 Closed state machine
**Prompt:** "Should Order delegate every transition to an extensible State implementation?"
**Must satisfy:** PAT-01, PAT-06, DOM-20, DOM-21
**Failure looks like:** Handlers can register arbitrary transitions or invalid transitions mutate the order. There is no test covering the closed set of outcomes.

### B6 Reference ownership
**Prompt:** "Can the cache decorator hand every waiting goroutine a pointer to the same mutable Go view?"
**Must satisfy:** PAT-04, BP-17, PRF-08
**Failure looks like:** The answer copies only the outer struct, assumes callers always treat the projection as immutable or does not distinguish hits from repeated loads.
