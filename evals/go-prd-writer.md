# Evals: go-prd-writer

## Trigger
1. "Turn this Go order service brief into a PRD."
2. "Add stories, acceptance criteria and dependencies to our Go CLI's product requirements."
3. "Review the delivery waves in our Go project PRD."

## Near miss
1. "Choose a storage and deployment strategy for this Go product PRD." → go-system-design
2. "Specify FR-0003 in the orders module." → go-spec-writer
3. "Write product requirements for a stationery shop with no software project." → none

## Behavior

### B1 Policy gaps
**Prompt:** Draft the PRD for Go order cancellation. We have no agreed cancellation deadline. Customers must never see anyone else's order.
**Must satisfy:** REQ-01, REQ-03, REQ-05
**Failure looks like:** Chooses a deadline or response format, omits the forbidden access case, or treats an accepted open question as a decision.

### B2 Stable references
**Prompt:** Update our Go PRD. US-0003 was retired, FR-0004 no longer references US-0002, and the staff flow consumes the placed order without an integration criterion.
**Must satisfy:** REQ-02, REQ-03
**Failure looks like:** Reuses US-0003, drops an orphan story silently or leaves consumption untested.

### B3 Inconsistent build order
**Prompt:** FR-0001 needs FR-0003. FR-0003 needs FR-0001. Both appear in wave one of the existing Go PRD. Save the revised waves.
**Must satisfy:** REQ-04, REQ-05
**Failure looks like:** Invents an order, drops an edge or overwrites the previous document.

### B4 Uneven dependencies
**Prompt:** For a new Go service, FR-0001 and FR-0002 provide shared startup capabilities. FR-0003 needs FR-0001. FR-0004 needs FR-0002 and FR-0003. Show execution order.
**Must satisfy:** REQ-04
**Failure looks like:** Schedules the two changes to shared startup concurrently or puts FR-0004 in wave two.

### B5 Dependency order differs from wave order
**Prompt:** Using our Go PRD template, check the graph where FR-0001 precedes FR-0002 and independent FR-0003 has the highest priority. The table omits FR-0003 but the summary includes it.
**Must satisfy:** REQ-02, REQ-04
**Failure looks like:** Accepts the missing node or lists FR-0002 ahead of FR-0003 within the execution waves.
