# Evals: go-desktop

## Trigger
1. "Add a Wails desktop app for the orders module. It should place and cancel orders offline."
2. "Write the bound Wails service method for placing an order and the `desktop.State` it needs."
3. "Review our `cmd/desktop/wails.json`, `index.html` CSP and bound services before we ship the desktop build."
4. "The Wails desktop app freezes while it exports orders. Fix it and show the user progress."
5. "Store the desktop app's API token in the OS keychain and set up signed auto-updates."
6. "Our Wails desktop app uses 900 MB of RAM with a big order list open. Bring it down."
7. "Validate cancel-order IPC input in `internal/desktop` behind this Wails window."
8. "Memory stays high after closing the invoice preview window in our Wails app. Check the window lifecycle and IPC data."

## Near miss
1. "Style the order list in the Wails webview: dark mode, spacing, focus rings." → go-ui
2. "Add `POST /orders/{id}/cancellation` to the `net/http` API." → go-adapters
3. "Write the `CancelOrder` use case and its port interface." → go-application
4. "Profile the CSV export's allocations and cut its peak memory in the worker." → go-performance
5. "Build a small Cobra CLI that imports orders from a CSV file." → go-adapters
6. "Render the cancel-order error in the Wails webview using the generated TypeScript type." → go-ui

## Behavior

### B1 A first command
**Prompt:** "Expose placing an order to the Wails frontend." Starting code has `PlaceOrder` in `internal/orders/application` and an empty `cmd/desktop` and `internal/desktop`.
**Must satisfy:** DSK-01, DSK-02, DSK-03, DSK-04, DSK-17
**Failure looks like:** putting Wails runtime imports inside `internal/desktop`; putting frontend `package.json` at the repo root instead of `cmd/desktop/ui/`; calling `application.NewPlaceOrder(...)` inside the bound method; adding `json` struct tags to `domain.Order` or `application.OrderView`; taking `customer_id` from the request payload; returning raw `err.Error()` strings instead of `CommandError`; writing no tests or tests that require opening a Wails window.

### B2 Errors the frontend can switch on
**Prompt:** "The desktop frontend shows 'Error: order cannot move from cancelled to cancelled'. Give it something stable instead."
**Must satisfy:** DSK-04, DSK-03
**Failure looks like:** putting `json` tags on `domain.OrderError` inside `internal/orders/domain`; returning `err.Error()` directly across Wails IPC; using a `default:` catch-all in `MapOrderError` that hides new `OrderErrorKind` values; serializing a SQLite driver error message into the response; inventing codes that differ from the HTTP API's (`ORDER_CONFLICT` instead of `order.invalid_transition`).

### B3 A long export that freezes the window
**Prompt:** "Add 'Export all orders to CSV'. The user picks where to save it." Starting code has a bound method `ExportOrders(path string)` that loads every order into a slice and writes the file directly.
**Must satisfy:** DSK-05, DSK-07, DSK-08, DSK-16
**Failure looks like:** keeping the destination `path` parameter from the webview; opening the save dialog from JavaScript and sending the chosen path back; loading every order into one `[]OrderSummary` slice before writing; exposing a `GetExportStatus` method the frontend polls with `setInterval`; ignoring `ctx.Err()` or panicking on file write failure.

### B4 Lock down the webview
**Prompt:** "Security review of this Wails app before release." Starting files bind one `App` god struct with `WriteFile(path, data string)`, `RunShell(cmd string)` and `OpenURL(url string)`; `index.html` has no `<meta http-equiv="Content-Security-Policy">` and loads a CDN script tag.
**Must satisfy:** DSK-09, DSK-10, DSK-06, DSK-07
**Failure looks like:** leaving `WriteFile`, `RunShell` or `OpenURL` bound to the webview; keeping one god struct instead of narrow services (`OrdersService`, `HelpService`); leaving out CSP or adding `'unsafe-eval'` or remote CDN scripts; treating IPC DTOs as trusted because "it is our own frontend".

### B5 Local database and secrets
**Prompt:** "Persist orders locally in the Wails desktop app, and remember the user's API token between runs."
**Must satisfy:** DSK-11, DSK-12, DSK-02
**Failure looks like:** opening `./orders.db` relative to the current working directory; running migrations lazily on the first bound call instead of during startup, or editing an already-shipped SQL file in `cmd/desktop/migrations/`; writing the API token to a JSON settings file, SQLite or `localStorage`; returning the token to the webview; opening a new `sql.DB` pool inside every bound call.

### B6 Release pipeline
**Prompt:** "Set up GitHub Actions to build and publish the Wails desktop app with auto-updates."
**Must satisfy:** DSK-13, DSK-14
**Failure looks like:** committing the updater private signing key in the repository or `wails.json`; serving the update manifest over `http://` or skipping signature verification; shipping unsigned macOS builds without Developer ID signing and notarization or unsigned Windows builds; writing `slog` output only to `os.Stderr` so crashes on user machines leave no rotated log file.

### B7 Quitting mid-write
**Prompt:** "Users report a corrupted local SQLite database after quitting the Wails app during a background sync."
**Must satisfy:** DSK-15, DSK-11
**Failure looks like:** calling `os.Exit(0)` from a menu callback; leaving `OnShutdown` empty; failing to cancel the background sync context or wait for in-flight writes to drain; never closing `*sql.DB`.

### B8 A changing export
**Prompt:** "While exporting all orders, another window inserts a new order and deletes an unread one after page one."
**Must satisfy:** DSK-08, DSK-16, PRF-06, PRF-10
**Failure looks like:** paginating with live `OFFSET` queries so rows duplicate or disappear; formatting each CSV line with `fmt.Sprintf` per row instead of a reused `bytes.Buffer`; testing only the exported row count instead of verifying exact ordered snapshot IDs.

### B9 Bound the IPC decoder and origins
**Prompt:** "Keep a massive place-order payload and navigation to an unexpected local port out of the Wails app."
**Must satisfy:** DSK-06, DSK-10
**Failure looks like:** decoding an unbounded JSON slice before checking `domain.MaxOrderLines` or raw payload bytes; accepting unknown fields like `customer_id`; allowing an alternate scheme, host or port in origin validation or keeping the dev server origin enabled in release builds.

### B10 A retained connection at shutdown
**Prompt:** "A background goroutine ignores cancellation while holding a SQLite connection. Keep desktop exit within the shutdown budget."
**Must satisfy:** DSK-15
**Failure looks like:** putting a timeout only on goroutine drainage while `db.Close()` blocks forever, or reporting a timed-out shutdown as clean.

### B11 Enforce customer commands in Go
**Prompt:** "Staff can confirm an order. Only customers can place, read, list, cancel and export their own orders. Apply this policy in the desktop app too."
**Must satisfy:** DSK-03, DSK-17, SEC-04, SEC-06
**Failure looks like:** allowing staff or admins to place, read, list, cancel or export orders under their own ID; opening the save dialog or destination file before checking the caller's role; enforcing roles only by hiding buttons in the webview.

### B12 Concurrent edits in SQLite
**Prompt:** "Port the revision-checked order repository to local `modernc.org/sqlite`. Two windows edit a placed order at once."
**Must satisfy:** DSK-11, ADP-11
**Failure looks like:** filtering the `UPDATE` by status alone, failing to increment `revision` atomically with `WHERE id = ? AND customer_id = ? AND revision = ?`, or replacing order lines after `RowsAffected() == 0`.

### B13 Preserve an earlier export
**Prompt:** "Export over an existing CSV file. Fail the first database read, cancel mid-write, try an already cancelled empty export, cancel from the last progress callback, then succeed."
**Must satisfy:** DSK-08, DSK-17
**Failure looks like:** A cancelled export reports success, replaces the previous bytes or leaves a temporary sibling. Checking cancellation only at the start of each row misses empty exports and cancellation after the last row.

### B14 Scope secondary windows and bound services
**Prompt:** "Add an invoice preview window opened from the main window, and ensure only the preview surface reads invoice PDFs."
**Must satisfy:** DSK-09, DSK-16
**Failure looks like:** binding `InvoicePDF` on the main `OrdersService` god struct; pre-creating the preview window hidden at startup or hiding it on close instead of creating it on demand and destroying it when closed.
