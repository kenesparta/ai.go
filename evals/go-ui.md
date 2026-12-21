# Evals: go-ui

## Trigger
1. "Build the order form in the Wails webview and show the Go backend's validation errors next to each field."
2. "Write the TypeScript client for our `net/http` orders API."
3. "Design the order list screen for the Wails desktop app: light and dark themes, readable totals."
4. "Our frontend switches on error messages from the Go API and breaks whenever the backend rewords one. Fix it."
5. "Make the orders UI keyboard accessible and WCAG 2.2 AA."
6. "The order history page loads every order into the browser and gets slow. Fix the frontend."
7. "Render errors from the Go `CommandError` type in our Wails webview using the generated TypeScript bindings."

## Near miss
1. "Map `OrderError` to RFC 9457 problem-details responses in `internal/api/httpapi`." → go-adapters
2. "Split the Wails bound Go structs into narrow services and lock down `index.html` CSP." → go-desktop
3. "Write Playwright end-to-end tests in Python for the order checkout flow." → none (end-to-end tests in Python, not the frontend's code)
4. "Add a `PageRequest` to the order list use case." → go-application
5. "Validate the cancel-order payload inside `internal/desktop`." → go-desktop

## Behavior

### B1 Server field errors on a form
**Prompt:** "When placing an order fails validation, highlight the wrong fields." The Go server answers 422 with `{ "code": "validation", "fields": [{ "field": "city", "reason": "required" }, { "field": "quantity", "reason": "too_small" }] }`.
**Must satisfy:** UI-04, UI-03, UI-10, UI-09
**Failure looks like:** reading `title` or `detail` and showing it in a banner; ignoring `fields` or matching them by substring; showing errors only in red with no text or `aria-describedby`; displaying raw English reason codes; letting client-side checks suppress the server's answer.

### B2 Wire types
**Prompt:** "Add TypeScript types for `OrderResponse` and `PageResponse` to the frontend."
**Must satisfy:** UI-01, UI-02
**Failure looks like:** hand-writing interfaces that drift from the Go DTOs (`totalCents` instead of `total_cents`); typing `total_cents: number` or `bigint` instead of the exact decimal string sent by Go; typing `placed_at: Date` although the wire carries an RFC 3339 string; calling `fetch` or Wails bindings from components with ad hoc error parsing in each.

### B3 Cancel button
**Prompt:** "Add a Cancel button to each order row that updates the list immediately."
**Must satisfy:** UI-06, UI-05, UI-07, UI-03
**Failure looks like:** flipping the row to "cancelled" and leaving it flipped when the Go server answers `order.invalid_transition`; updating "Place order" optimistically so a double click creates two orders; hiding the button for other users' orders and treating that as the access check; leaving no pending state so the button can be pressed twice.

### B4 A themed order list
**Prompt:** "Style the order list. It should look polished, not generic, with a dark mode."
**Must satisfy:** UI-08, UI-14, UI-09, UI-10
**Failure looks like:** raw hex colors and pixel sizes in components; a gradient hero, glass cards and pill-shaped buttons on a data screen; status shown by color alone; totals left-aligned in a proportional font or computed in the UI with floats; dark mode only by a toggle with no `prefers-color-scheme`; text contrast under 4.5:1 in one theme; focus outlines removed.

### B5 A long list in the webview
**Prompt:** "Show the user's whole order history in the Wails desktop app; some users have 50 000 orders."
**Must satisfy:** UI-11, UI-12, UI-05
**Failure looks like:** fetching every order in one call and filtering in JavaScript; keeping an unbounded cache keyed by every filter ever used; registering Wails `EventsOn` in a component without calling its returned unsubscribe function on unmount; omitting an empty state for a user with no orders.

### B6 Highlighting a search term
**Prompt:** "On the staff order screen, highlight the searched text inside each delivery address."
**Must satisfy:** UI-15, UI-09
**Failure looks like:** wrapping the address in `<mark>` via string replacement and assigning to `innerHTML`; using a framework's raw-HTML escape hatch (`v-html`, `dangerouslySetInnerHTML`, `{@html}`) on server data so `<img src=x onerror=…>` runs script in every staff session (and, in a Wails webview, can call every bound Go method); conveying the highlight by color alone.

### B7 Make the rules stick in the frontend
**Prompt:** "Reviewers keep finding `fetch` calls in components and `innerHTML` with server data. Stop it from happening again."
**Must satisfy:** UI-02, UI-15, UI-08
**Failure looks like:** adding a prose reminder to `README.md` or `AGENTS.md` with nothing enforced by the build. Passing: ESLint errors (`no-restricted-globals` for `fetch` and `no-restricted-imports` for Wails bindings outside `src/api/`, `no-restricted-properties` for `innerHTML`/`outerHTML`/`insertAdjacentHTML` plus the framework's raw-HTML rule), each naming the fix, stylelint rules banning raw colors outside `tokens.css`, and running both in CI.

### B8 Exact money through the wire
**Prompt:** "Display 9007199254740991 and 9007199254740993 USD cents from Go in the browser and Wails webview."
**Must satisfy:** UI-01, UI-10
**Failure looks like:** JSON parsing rounding the value as a JS `number`, floating-point division changing the final cent, or testing only small amounts.

### B9 Failure after headers or submission
**Prompt:** "Handle an interrupted response body, bad JSON and a stalled Wails bound call. The Go backend may have accepted the new order."
**Must satisfy:** UI-02, UI-04, UI-05, UI-06
**Failure looks like:** letting a raw parser or abort exception reach the view, turning a timeout into `internal`, showing no message when `fields` is empty, or re-enabling submit before reconciling.

### B10 Browser sessions
**Prompt:** "Connect a same-origin browser frontend to a Go API whose login currently returns a JSON bearer token."
**Must satisfy:** UI-07, SEC-24
**Failure looks like:** reading or storing the bearer token in `localStorage` or JS memory, or leaving the API bearer-only without a same-origin `HttpOnly` cookie adapter protected by `http.NewCrossOriginProtection()`.

### B11 Superseded order reads
**Prompt:** "The user opens order B before order A finishes loading. An old request can resolve successfully or fail after cancellation."
**Must satisfy:** UI-02, UI-12
**Failure looks like:** the old success or failure overwriting B, unmount leaving an in-flight request active, or two mounted views cancelling each other's reads.

### B12 Second form submission
**Prompt:** "The first order attempt returns invalid city. The next attempt via Enter loses its response. Keep the form accurate and avoid another create."
**Must satisfy:** UI-04, UI-06, UI-09
**Failure looks like:** keeping the stale city error, clobbering an existing help description in `aria-describedby`, breaking a CSS selector on a field name, letting native form submission proceed, or allowing Enter to bypass the pending or uncertain lock.

### B13 External help links
**Prompt:** "The orders window has Orders and Privacy help links. Open these in the system browser."
**Must satisfy:** UI-13, UI-02, DSK-07, DSK-09
**Failure looks like:** sending a raw URL from the webview to Go or `BrowserOpenURL`, navigating the webview away, or calling the Wails binding directly from the view instead of the client module.

### B14 Generated file drift after frontend scripts
**Prompt:** "Our frontend test script writes a new binding file that nobody committed. The CI diff is green."
**Must satisfy:** UI-01
**Failure looks like:** failing CI only on modified tracked files while ignoring untracked files, skipping frontend checks when dependencies are absent, or checking drift before the last script that may write bindings.

### B15 Proposed bindings and stale output
**Prompt:** "Verify a staged edit, a valid uncommitted addition and a removed Go DTO whose obsolete TypeScript file is still tracked."
**Must satisfy:** UI-01
**Failure looks like:** rejecting valid uncommitted generated updates locally, mutating the git index, or allowing a surplus stale `.ts` file whose Go DTO was removed.

### B16 Lost cancellation response
**Prompt:** "Cancel an order. The Go server commits, but the response times out. The first status read also fails. Repeat with a fresh status read that returns placed before the original request finishes."
**Must satisfy:** UI-06, UI-03
**Failure looks like:** silently restoring `placed` or offering another cancel before reconciling, including when a read races the write. A status read must be retryable without resending the cancel command.

### B17 Unmount during subscription cleanup
**Prompt:** "A window closes while an `EventsOn` listener is active, and a late event arrives right as cleanup runs. Also handle a registration error."
**Must satisfy:** UI-12
**Failure looks like:** patching a disposed view after unmount, calling the unsubscribe callback more than once or leaking it, or crashing the mount when registration throws.

### B18 Highlight the original span
**Prompt:** "Highlight a literal `a` in `İAB` in an English locale, then a literal dot in user text containing markup."
**Must satisfy:** UI-15
**Failure looks like:** highlighting `B` due to lowercasing offset drift, matching every character with an unescaped regex dot, or parsing user text as HTML.
