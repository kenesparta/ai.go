# Views

How screens render asynchronous data, handle writes and uncertainty without double-submitting, enforce trust boundaries against Go backends, paginate long collections, and clean up every subscription and Wails `EventsOn` listener.

Contents:

1. [UI-05 Four states](#ui-05-four-states)
2. [UI-06 Optimistic only when idempotent](#ui-06-optimistic-only-when-idempotent)
3. [UI-07 The UI never decides access](#ui-07-the-ui-never-decides-access)
4. [UI-11 Pages, not collections](#ui-11-pages-not-collections)
5. [UI-12 A frontend memory budget](#ui-12-a-frontend-memory-budget)
6. [Pitfalls](#pitfalls)

## UI-05 Four states

Every view backed by an async request moves through four states. Model them as a discriminated union so forgetting one becomes a TypeScript compile error:

```ts
type Loadable<T> =
  | { state: "loading" }
  | { state: "empty" }
  | { state: "error"; error: AppError; retry?: () => void }
  | { state: "ready"; data: T };
```

| State | Renders | Notes |
|---|---|---|
| loading | a skeleton matching content height, or spinner after ~300 ms | set `aria-busy="true"` on the region; avoid layout shift |
| empty | what is missing and the primary next action ("No orders yet. Place your first order.") | distinct from error: an empty page is a successful response |
| error | translated copy keyed by `code` (UI-03), with Retry only for safe reads | never offer blind Retry on a create that may have committed |
| ready | the data and pagination controls | |

**Bad**: renders only the success path.

```ts
const page = await orders.list({ limit: 50, offset: 0 });
for (const o of page.items) list.append(row(o)); // blank on empty, silent freeze on error
```

**Good**: renders all four states explicitly.

```ts
function render(view: Loadable<PageResponse<OrderSummaryResponse>>) {
  region.setAttribute("aria-busy", String(view.state === "loading"));
  switch (view.state) {
    case "loading": return region.replaceChildren(skeletonRows(10));
    case "empty":   return region.replaceChildren(emptyState(t("orders.empty"), t("orders.place_first")));
    case "error":   return region.replaceChildren(errorState(message(view.error), view.retry));
    case "ready":   return region.replaceChildren(...view.data.items.map(row), pager(view.data));
  }
}
```

## UI-06 Optimistic only when idempotent

Show a state change optimistically only when repeating the operation is idempotent (such as a `PUT` setting a preference) and roll back only on a definitive server refusal (`invalid`, `forbidden`, `unauthenticated`, `rate_limited`). Non-idempotent creates (`PlaceOrder`) and state transitions (`CancelOrder`) show a pending indicator while disabled. When a timeout, offline drop or 500 leaves the outcome uncertain, reconcile via a fresh read before re-enabling submission — never blindly re-send or restore the old state.

| Operation | Strategy |
|---|---|
| Idempotent `PUT` setting a value | Optimistic with captured prior state; roll back only on definitive refusal |
| `CancelOrder` / `ConfirmOrder` | Pending indicator while disabled; on timeout/500 reconcile with fresh `orders.get(id, { fresh: true })` |
| `PlaceOrder` (without idempotency key) | Disabled while pending; unlock only on definitive refusal; on uncertain failure link to order status |

**Bad**: flips immediately with no rollback and allows double clicks.

```ts
cancelButton.onclick = async () => {
  row.status = "cancelled"; renderRow(row);
  await orders.cancel(row.id); // refusal leaves the UI lying
};
```

**Good**: pending state, definitive-refusal handling, and read-only reconciliation for cancellation.

```ts
async function reconcileCancellation(uncertain: boolean) {
  try {
    const current = await orders.get(row.id, { fresh: true });
    const canCancel = current.status === "placed" || current.status === "confirmed";
    if (uncertain && canCancel) {
      showStatusRetry(() => reconcileCancellation(true));
      return;
    }
    row.status = current.status;
    renderRow(row);
    cancelButton.disabled = !canCancel;
  } catch {
    showStatusRetry(() => reconcileCancellation(uncertain));
  }
}

cancelButton.onclick = async () => {
  if (cancelButton.disabled) return;
  cancelButton.disabled = true;
  showPending(row);
  try {
    await orders.cancel(row.id);
  } catch (error) {
    const failure = error as AppError;
    if (["invalid", "forbidden", "unauthenticated", "rate_limited"].includes(failure.kind)) {
      renderRow(row);
      showNotice(cancelFailed(failure));
      cancelButton.disabled = false;
      return;
    }
    if (failure.kind === "conflict") showNotice(cancelFailed(failure));
    await reconcileCancellation(failure.kind !== "conflict");
    return;
  }
  row.status = "cancelled";
  renderRow(row);
};
```

Handle form submission once in `form.onsubmit` (covering both Enter and click), calling `event.preventDefault()` before checking the disabled lock so duplicate keyboard submits cannot trigger native navigation or a second `PlaceOrder`:

```ts
form.onsubmit = async (event) => {
  event.preventDefault();
  if (placeButton.disabled) return;
  placeButton.disabled = true;
  try {
    goTo(await orders.place(formRequest()));
  } catch (error) {
    const failure = error as AppError;
    showFieldErrors(form, failure); // includes a form-wide fallback
    if (failure.kind === "invalid" || failure.kind === "forbidden" ||
        failure.kind === "unauthenticated" || failure.kind === "rate_limited") {
      placeButton.disabled = false; // definitive refusal
      return;
    }
    // The Go backend may have committed. Offer a read-only status check and keep submit locked.
    showOrderStatusLink();
  }
};
```

## UI-07 The UI never decides access

Hiding the "Confirm order" button from customer accounts improves clarity, not security: anyone with devtools can invoke `POST /orders/{id}/confirm` or call bound Wails methods directly. The Go server and `internal/desktop` enforce every role and ownership check (SEC-02, SEC-04, SEC-22, DSK-03), and the UI handles `forbidden` (403) and `not_found` (404, also returned for another user's order).

Never expose session tokens to JavaScript. In a browser frontend (`web/`), authenticate through a same-origin cookie adapter (`POST /auth/session`, `POST /auth/logout`) setting `HttpOnly; Secure; SameSite=Lax` cookies protected by `http.NewCrossOriginProtection()` (SEC-24), reserving bearer `/auth/login` for non-browser clients. In a Wails desktop app (`cmd/desktop/ui/`), tokens stay in Go and the OS keychain (DSK-12) and never enter `localStorage` or JS memory.

**Bad**: stores a bearer token in `localStorage` and treats a client role check as enforcement.

```ts
localStorage.setItem("token", session.token);
if (me.role === "staff") {
  await request(`/orders/${id}/confirm`, {
    method: "POST",
    headers: { authorization: `Bearer ${localStorage.getItem("token")}` },
  });
}
```

**Good**: role shapes visibility only; Go enforces authorization and the UI handles refusals.

```ts
confirmButton.hidden = !me.permissions.includes("orders.confirm");

try {
  await orders.confirm(id);
} catch (error) {
  const e = error as AppError;
  if (e.kind === "forbidden") showNotice(t("error.kind.forbidden"));
  else if (e.kind === "not_found") showGone();
  else showError(e);
}
```

External desktop actions obey the same boundary: buttons invoke named topics through the `help` client module rather than passing URLs or calling Wails bindings directly (UI-02, UI-13, DSK-07):

```ts
// Both controls are buttons with type="button".
ordersHelp.onclick = () => help.open("orders").catch(showError);
privacyHelp.onclick = () => help.open("privacy").catch(showError);
```

## UI-11 Pages, not collections

The Go backend caps every list with `sharedkernel.NewPageRequest` (APP-16, DSK-16). Request one page with the active filter and render `page.total` from the server. Never fetch an entire order history to filter or count it in JavaScript: 50,000 rows bloat the webview heap and stall renders. For long scrolling tables beyond a few hundred rows, virtualize the viewport and release far-off pages.

**Bad**: loads every order into JS memory.

```ts
const all = await orders.listAll();
const shipped = all.filter((o) => o.status === "shipped");
counter.textContent = String(shipped.length);
```

**Good**: one server-filtered page and the server-provided total.

```ts
const page = await orders.list({ status: "shipped", limit: 50, offset: pageIndex * 50 });
counter.textContent = t("orders.count", { count: page.total });
```

## UI-12 A frontend memory budget

A Wails webview can stay open for weeks. Keep memory flat across navigation and updates:

- **Bundle size**: enforce per-entry size budgets in CI (`size-limit`) so startup parse time and memory stay bounded.
- **Bounded caches**: cap entry count and TTL, key by owner and query parameters, and clear completely on sign-out.
- **Complete cleanup**: tear down every resource in the unmount hook — Wails `EventsOn` unsubscribe callbacks, `window.addEventListener`, `setInterval`, `ResizeObserver` and `AbortController`.

**Bad**: registers a Wails event listener on every mount and leaks it forever.

```ts
function mountOrderList() {
  EventsOn("order-updated", (payload: OrderSummaryResponse) => patchRow(payload));
}
```

**Good**: ties the `EventsOn` unsubscribe handle and DOM listeners to one `AbortController` so unmount cleans up once, late events are ignored after disposal, and registration failures notify cleanly.

```ts
function mountOrderList(): () => void {
  const controller = new AbortController();
  const { signal } = controller;
  try {
    const stop = EventsOn("order-updated", (payload: OrderSummaryResponse) => {
      if (!signal.aborted) patchRow(payload);
    });
    signal.addEventListener("abort", stop, { once: true });
  } catch {
    if (!signal.aborted) showNotice(t("orders.updates_unavailable"));
  }
  window.addEventListener("resize", layout, { signal });
  return () => controller.abort();
}
```

Inspect webview memory alongside the Go process in the OS task manager (WKWebView / WebView2 / WebKitGTK child processes) and browser devtools heap snapshots.

## Pitfalls

- Rendering the empty state before the initial load finishes: flashes "No orders" on every visit (UI-05).
- Offering a Retry button on an errored `PlaceOrder`: can create a duplicate order when the first request timed out after committing (UI-05, UI-06).
- Re-enabling Cancel after a fresh read returns `placed` while the original timed-out cancel request may still be running: wait until resolved or offer status re-check only (UI-06).
- Ignoring the return value of Wails `EventsOn`: each remount stacks another live listener and leaks view closures (UI-12).
- Using `offset` pagination on rapidly mutating feeds without keyset cursors: rows repeat across page turns (UI-11).
