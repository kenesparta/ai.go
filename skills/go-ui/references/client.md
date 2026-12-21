# The client and its contract

How a TypeScript frontend talks to its Go backend (`internal/api/httpapi` or `internal/desktop`): generated wire types, the single client module, error handling by `code`, form field mapping, and safe text rendering. Examples match the DTOs in `model/internal/desktop/commands.go` and the committed bindings in `model/cmd/desktop/ui/src/bindings/`.

Contents:

1. [UI-01 Generated wire types](#ui-01-generated-wire-types)
2. [UI-02 One client module per backend](#ui-02-one-client-module-per-backend)
3. [UI-03 Errors by code](#ui-03-errors-by-code)
4. [UI-04 Server field errors on forms](#ui-04-server-field-errors-on-forms)
5. [UI-15 Text, never HTML](#ui-15-text-never-html)
6. [Pitfalls](#pitfalls)

## UI-01 Generated wire types

Go DTO structs are the contract, so TypeScript wire types are generated from them — using `github.com/gzuidhof/tygo` for HTTP APIs (`internal/api/httpapi` -> `web/src/bindings/`) and Wails bindings or `tygo` for desktop (`internal/desktop` -> `cmd/desktop/ui/src/bindings/`). Commit the generated `.ts` files alongside the Go DTO changes, and compare every filename and byte against a clean isolated generation locally and in CI so missing, modified or stale deleted-DTO files fail the build. Never hand-write wire interfaces beside Go DTOs.

Match the exact JSON representation on the wire. Serialize monetary minor units as decimal strings at the Go adapter boundary (`domain.FormatCents(view.TotalCents)`) because JavaScript `JSON.parse` rounds numbers past `Number.MAX_SAFE_INTEGER` (2^53 − 1).

| Go DTO field | On the wire | TypeScript type |
|---|---|---|
| `TotalCents string` (`json:"total_cents"`) | exact decimal digits | `string` |
| `Total int64` (`json:"total"`) | safe JSON integer (counts, offsets within ±(2^53 − 1)) | `number` (use `string` if range can exceed safe integers) |
| `PlacedAt string` (`json:"placed_at"`) | RFC 3339 UTC timestamp string | `string` (nullable pointer `*string` -> `string \| null`) |

**Bad**: a hand-written interface that has already drifted from Go.

```ts
export interface OrderResponse {
  id: string;
  totalCents: number;     // Go sends total_cents as an exact decimal string
  placedAt: Date;         // JSON carries an RFC 3339 string, never a Date
  status: "placed" | "confirmed" | "shipped"; // "cancelled" was added in Go last month
}
```

**Good**: Go DTO in `internal/desktop/commands.go` and generated binding in `cmd/desktop/ui/src/bindings/OrderResponse.ts`.

```go
type OrderResponse struct {
	ID         string              `json:"id"`
	Status     string              `json:"status"`
	Street     string              `json:"street"`
	City       string              `json:"city"`
	PostalCode string              `json:"postal_code"`
	TotalCents string              `json:"total_cents"`
	Currency   string              `json:"currency"`
	Lines      []OrderLineResponse `json:"lines"`
	PlacedAt   string              `json:"placed_at"`
	ShippedAt  *string             `json:"shipped_at,omitempty"`
}
```

```ts
// cmd/desktop/ui/src/bindings/OrderResponse.ts (generated from Go DTOs)
import type { OrderLineResponse } from "./OrderLineResponse";

export interface OrderResponse {
  id: string;
  status: string;
  street: string;
  city: string;
  postal_code: string;
  total_cents: string;
  currency: string;
  lines: OrderLineResponse[];
  placed_at: string;
  shipped_at?: string | null;
}
```

Generate `CommandError` the same way so its `kind` union stays exhaustive:

```ts
// cmd/desktop/ui/src/bindings/CommandError.ts
export type CommandError = {
  kind: "invalid" | "forbidden" | "not_found" | "conflict" | "internal";
  code: string;
  fields?: FieldError[];
};
```

Keep `status` as `string` on the wire and map it through the message catalog (UI-10) with an unknown-value fallback so adding a backend status never crashes older clients.

## UI-02 One client module per backend

Every backend call goes through one module (`src/api/client.ts`). It attaches deadlines, wires abort signals, parses success payloads, validates error envelopes, and normalizes every transport or decoding failure into `AppError`. Components call `orders.get(id, { signal })` and never import `fetch` or Wails generated bindings directly.

```ts
// src/api/errors.ts
export type AppError = {
  kind: "invalid" | "forbidden" | "not_found" | "conflict" | "internal"
      | "unauthenticated" | "rate_limited" | "offline" | "timeout" | "aborted";
  code: string;
  fields: FieldError[];
};
```

**Bad**: components call `fetch` directly with no timeout, no abort, and raw prose alerts.

```ts
async function showOrder(id: string) {
  const res = await fetch(`/orders/${id}`);
  if (!res.ok) alert((await res.json()).detail);
  render(await res.json()); // a slow answer for an earlier id overwrites the newer one
}
```

**Good**: the browser HTTP client (`web/src/api/client.ts`).

```ts
const TIMEOUT_MS = 10_000;

export async function request<T>(path: string, init: RequestInit & { signal?: AbortSignal } = {}): Promise<T> {
  const timeout = AbortSignal.timeout(TIMEOUT_MS);
  const signal = init.signal ? AbortSignal.any([init.signal, timeout]) : timeout;
  let failure: AppError;
  try {
    const res = await fetch(path, { ...init, signal, credentials: "same-origin" });
    if (res.ok) return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
    failure = await toAppError(res); // parse and validate the problem details here too
  } catch (cause) {
    const kind = timeout.aborted ? "timeout"
      : signal.aborted || (cause instanceof DOMException && cause.name === "AbortError") ? "aborted"
      : cause instanceof SyntaxError ? "internal" : "offline";
    throw { kind, code: kind, fields: [] } satisfies AppError;
  }
  throw failure;
}

export const orders = {
  get: (id: string, opts?: { signal?: AbortSignal }) =>
    request<OrderResponse>(`/orders/${encodeURIComponent(id)}`, opts),
};
```

Validate RFC 9457 problem details before passing them to views, mapping HTTP status to `kind` and normalizing absent `fields` to `[]`:

```ts
async function toAppError(res: Response): Promise<AppError> {
  const kinds: Partial<Record<number, AppError["kind"]>> = {
    400: "invalid", 401: "unauthenticated", 403: "forbidden", 404: "not_found",
    409: "conflict", 413: "invalid", 415: "invalid", 422: "invalid", 429: "rate_limited",
  };
  const body: unknown = await res.json();
  if (!body || typeof body !== "object" || !("code" in body) || typeof body.code !== "string") {
    throw new SyntaxError("invalid problem");
  }
  const hints = "fields" in body ? body.fields : [];
  if (!Array.isArray(hints)) throw new SyntaxError("invalid hints");
  const fields: FieldError[] = [];
  for (const hint of hints as unknown[]) {
    if (!hint || typeof hint !== "object" || !("field" in hint) || typeof hint.field !== "string" ||
        !("reason" in hint) || typeof hint.reason !== "string") throw new SyntaxError("invalid hint");
    fields.push({ field: hint.field, reason: hint.reason });
  }
  return { kind: kinds[res.status] ?? "internal", code: body.code, fields };
}
```

Create one loader per mounted view, abort superseded loads, check `signal.aborted` after `await` (important for Wails bindings, which cannot cancel an in-flight Go call from JS), and call `dispose()` on unmount:

```ts
function mountOrder() {
  let current: AbortController | undefined;
  async function load(id: string) {
    current?.abort();
    const controller = new AbortController();
    current = controller;
    const { signal } = controller;
    try {
      const order = await orders.get(id, { signal });
      if (!signal.aborted) show(order);
    } catch (error) {
      if (!signal.aborted) showError(error as AppError);
    } finally {
      if (current === controller) current = undefined;
    }
  }
  return { load, dispose: () => current?.abort() };
}
```

**Good**: the Wails desktop client (`cmd/desktop/ui/src/api/client.ts`). Generated Wails bindings (`PlaceOrder`, `GetOrder`, `ListOrders`, `CancelOrder`, `ConfirmOrder`, `OpenHelp`) do not accept an `AbortSignal`, so `call<T>` races each invocation against a timer and parses both structured `CommandError` objects and JSON-encoded `CommandError` error strings, falling back to `internal` on malformed prose.

```ts
export async function call<T>(fn: () => Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(timeoutError()), TIMEOUT_MS);
  });
  try {
    const result = fn().catch((raw: unknown) => {
      let parsed: unknown = raw;
      if (typeof raw === "string") {
        try { parsed = JSON.parse(raw); } catch { parsed = null; }
      }
      throw isCommandError(parsed)
        ? { kind: parsed.kind, code: parsed.code, fields: parsed.fields ?? [] }
        : { kind: "internal", code: "internal", fields: [] };
    });
    return await Promise.race([result, timeout]);
  } finally {
    clearTimeout(timer);
  }
}

export const orders = {
  place: (req: PlaceOrderRequest) => call<CreatedResponse>(() => PlaceOrder(req)),
  get: (id: string) => call<OrderResponse>(() => GetOrder(id)),
  list: (req: ListOrdersRequest) => call<PageResponse<OrderSummaryResponse>>(() => ListOrders(req)),
  cancel: (id: string) => call<void>(() => CancelOrder(id)),
  confirm: (id: string) => call<void>(() => ConfirmOrder(id)),
};
```

A timeout stops waiting in the UI while Go may still finish the operation (UI-06). External help links go through the same client with a generated `HelpTopic` so Go picks the allowlisted URL (DSK-07, DSK-10):

```ts
export const help = {
  open: (topic: HelpTopic) => call<void>(() => OpenHelp(topic)),
};
```

## UI-03 Errors by code

`code` is the stable wire contract (`order.invalid_transition`, `validation`, `auth.forbidden`). `title` and `detail` are human prose that may change in any Go release. Switch on `code` for cases the screen handles specifically and fall back on `kind` for everything else.

**Bad**: matching English prose.

```ts
if (problem.detail.includes("already shipped")) showNotice("Too late to cancel");
```

**Good**: switch on `code`, fall back on `kind`.

```ts
function cancelFailed(error: AppError): string {
  switch (error.code) {
    case "order.invalid_transition": return t("order.cancel.too_late");
    case "order.not_found":          return t("order.gone");
  }
  return t(`error.kind.${error.kind}`); // conflict, internal, offline, ...
}
```

## UI-04 Server field errors on forms

A 422 problem response (or desktop `CommandError` with `kind: "invalid"`) returns `fields: [{ field, reason }]`, where `field` is the Go DTO field name (`city`, `postal_code`, `sku`, `quantity`) and `reason` is a static code (`required`, `too_long`, `too_small`, `invalid_format`). Map each entry to its form control via `form.elements.namedItem(field)` (never interpolate untrusted field names into CSS selectors), link a permanent error slot with `aria-describedby` alongside existing help text, mark `aria-invalid="true"`, move focus to the first invalid control, and show a live-region summary fallback when `fields` is empty or contains unplaced keys.

**Bad**: ignoring `fields` and showing raw backend prose.

```ts
catch (error) { banner.textContent = (error as any).detail ?? "Something went wrong"; }
```

**Good**

```html
<label for="city">City</label>
<input id="city" name="city" aria-describedby="city-help city-error">
<span id="city-help">Use your delivery city.</span>
<span id="city-error" data-error-for="city"></span>
<div id="summary" role="alert"></div>
```

```ts
function showFieldErrors(form: HTMLFormElement, error: AppError) {
  summary.textContent = "";
  const slots = new Map<string, HTMLElement>();
  for (const slot of form.querySelectorAll<HTMLElement>("[data-error-for]")) {
    const field = slot.dataset.errorFor;
    if (!field) continue;
    slots.set(field, slot);
    slot.textContent = "";
    const input = form.elements.namedItem(field);
    if (input instanceof HTMLElement) input.removeAttribute("aria-invalid");
  }
  if (!error.fields.length) {
    summary.textContent = message(error);
    return;
  }
  let first: HTMLElement | undefined;
  const unplaced: string[] = [];
  for (const { field, reason } of error.fields) {
    const input = form.elements.namedItem(field);
    const slot = slots.get(field);
    const text = t(`field.reason.${reason}`, { field: t(`field.name.${field}`) });
    if (!(input instanceof HTMLElement) || !slot) { unplaced.push(text); continue; }
    input.setAttribute("aria-invalid", "true");
    slot.textContent = text;
    first ??= input;
  }
  summary.textContent = unplaced.join(" ");
  first?.focus();
}
```

## UI-15 Text, never HTML

Render every string from Go or user input (street names, SKUs, search queries) as text via `textContent`, `createTextNode` or framework text interpolation — never `innerHTML`, `outerHTML`, `insertAdjacentHTML`, `dangerouslySetInnerHTML`, `v-html` or `{@html}`. In a browser, XSS acts as the signed-in user; in a Wails webview, XSS invokes every bound Go service method (DSK-09, DSK-10).

**Bad**: building `<mark>` markup with string replacement.

```ts
cell.innerHTML = address.street.replace(term, `<mark>${term}</mark>`);
```

**Good**: literal regex matching on the original string (avoiding Unicode lowercasing offset drift such as `İAB`), building text nodes and `<mark>` elements with zero HTML parsing.

```ts
function highlight(cell: HTMLElement, text: string, term: string) {
  cell.replaceChildren();
  if (!term) {
    cell.append(text);
    return;
  }
  const literal = new RegExp(RegExp.escape(term), "giu");
  let from = 0;
  for (const match of text.matchAll(literal)) {
    cell.append(text.slice(from, match.index));
    const mark = document.createElement("mark");
    mark.textContent = match[0];
    cell.append(mark);
    from = match.index + match[0].length;
  }
  cell.append(text.slice(from));
}
```

Use a standards-compatible `RegExp.escape` polyfill if targeting older webviews. `<mark>` conveys highlight semantics beyond color alone (UI-09).

## Pitfalls

- Committing `tygo` or Wails bindings once without a CI drift check: they silently drift like hand-written types (UI-01).
- Passing `AbortSignal.timeout` without `AbortSignal.any([init.signal, timeout])`: view unmount no longer aborts in-flight requests (UI-02).
- Calling `res.json()` on a `204 No Content` response: throws `SyntaxError` and displays an error after a successful action (UI-02).
- Assuming every Wails rejection is a structured object: malformed payloads or runtime failures reject with plain strings (UI-02).
- Interpolating `error.fields[i].field` into `querySelector(`[name="${field}"]`)`: characters like `lines[` break the selector (UI-04).
- Lowercasing `text` before slicing match indices: Turkish dotted `İ` expands to two code units and shifts every highlight offset (UI-15).
