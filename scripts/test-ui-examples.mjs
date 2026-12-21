// Execute the published TypeScript examples in skills/go-ui/references/ against local
// transport and DOM fakes, and verify alignment with model/cmd/desktop/ui/src/bindings/.
// Run with Node 24 or newer.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { stripTypeScriptTypes } from "node:module";
import { test } from "node:test";
import { runInNewContext } from "node:vm";

function example(file, marker) {
  const url = new URL("../skills/go-ui/references/" + file + ".md", import.meta.url);
  const blocks = readFileSync(url, "utf8").matchAll(/^```ts\n([\s\S]*?)^```$/gm);
  const matches = Array.from(blocks, ([, text]) => text).filter(text => text.includes(marker));
  assert.equal(matches.length, 1, "expected one example containing " + marker);
  return stripTypeScriptTypes(matches[0].replace(/^export /gm, ""));
}

function binding(name) {
  const url = new URL("../model/cmd/desktop/ui/src/bindings/" + name + ".ts", import.meta.url);
  return readFileSync(url, "utf8");
}

test("generated money types and localized formatting preserve every cent", () => {
  assert.match(binding("OrderLineResponse"), /unit_price_cents: string/);
  for (const name of ["OrderResponse", "OrderSummaryResponse"]) {
    assert.match(binding(name), /total_cents: string/);
  }
  const code = example("design", "function formatCents");
  for (const [value, expected] of [
    ["0", "$0.00"], ["1", "$0.01"], ["9007199254740991", "$90,071,992,547,409.91"],
    ["9007199254740993", "$90,071,992,547,409.93"], ["9223372036854775807", "$92,233,720,368,547,758.07"],
  ]) {
    const order = JSON.parse(JSON.stringify({ total_cents: value, currency: "usd", placed_at: "2026-01-01T00:00Z" }));
    const total = {};
    runInNewContext(code, { order, total, locale: "en-US", label: {}, page: { total: 1 }, t: () => "", placed: {} });
    assert.equal(total.textContent, expected);
  }
});

test("browser reads normalize malformed problems and aborts after headers", async () => {
  const code = example("client", "function request<T>") + "\n" + example("client", "function toAppError");
  const request = runInNewContext(code + "\nrequest", {
    AbortSignal, DOMException,
    fetch: async path => {
      if (path === "abort") {
        return new Response(new ReadableStream({ start(c) { c.error(new DOMException("aborted", "AbortError")); } }));
      }
      if (path === "invalid") return Response.json({ code: "validation", fields: [null] }, { status: 422 });
      if (path === "denied") return Response.json({ code: "auth.forbidden" }, { status: 403 });
      return new Response("{", { status: path === "error" ? 500 : 200 });
    },
    SyntaxError,
  });
  for (const [path, kind] of [["success", "internal"], ["error", "internal"], ["invalid", "internal"], ["abort", "aborted"]]) {
    await assert.rejects(request(path), e => e.kind === kind && Array.isArray(e.fields));
  }
  await assert.rejects(request("denied"), e => e.kind === "forbidden" && e.code === "auth.forbidden" && e.fields.length === 0);
});

test("a stalled Wails invocation stays a timeout and CommandError keeps its kind", async () => {
  const code = example("client", "function call<T>");
  const kinds = binding("CommandError").match(/kind:\s*([^;]+);/)[1].split("|").map(s => JSON.parse(s.trim()));
  const call = runInNewContext(code + "\ncall", {
    TIMEOUT_MS: 5, setTimeout, clearTimeout,
    timeoutError: () => ({ kind: "timeout", code: "timeout", fields: [] }),
    isCommandError: e => Boolean(e && typeof e === "object" && kinds.includes(e.kind) && typeof e.code === "string"),
    PlaceOrder: () => Promise.resolve({ id: "1" }),
    GetOrder: () => Promise.resolve({}),
    ListOrders: () => Promise.resolve({ items: [], total: 0 }),
    CancelOrder: () => Promise.resolve(),
    ConfirmOrder: () => Promise.resolve(),
  });
  await assert.rejects(call(() => new Promise(() => {})), e => e.kind === "timeout");
  await assert.rejects(
    call(() => Promise.reject(JSON.stringify({ kind: "forbidden", code: "auth.forbidden" }))),
    e => e.kind === "forbidden" && e.code === "auth.forbidden",
  );
  await assert.rejects(
    call(() => Promise.reject("raw backend panic text")),
    e => e.kind === "internal" && e.code === "internal",
  );
});

test("a lost create response shows a message and blocks duplicate submissions", async () => {
  const code = example("client", "function showFieldErrors") + "\n" + example("views", "form.onsubmit");
  for (const kind of ["timeout", "internal", "offline", "invalid", "forbidden"]) {
    const placeButton = { disabled: false };
    const summary = {};
    const form = { querySelectorAll: () => [] };
    let submitted = 0;
    let prevented = 0;
    let statusAvailable = false;
    runInNewContext(code, {
      placeButton, cancelButton: {}, summary, form, formRequest: () => ({}), goTo() {},
      message: failure => failure.code, showOrderStatusLink() { statusAvailable = true; },
      orders: { async place() { submitted++; throw { kind, code: kind, fields: [] }; } },
    });
    const submit = () => form.onsubmit({ preventDefault() { prevented++; } });
    await Promise.all([submit(), submit()]);
    assert.equal(prevented, 2);
    assert.equal(summary.textContent, kind);
    const uncertain = !["invalid", "forbidden"].includes(kind);
    assert.equal(placeButton.disabled, uncertain);
    assert.equal(statusAvailable, uncertain);
    if (uncertain) await submit();
    assert.equal(submitted, 1);
  }
});

test("a new result clears old field errors while preserving help descriptions", () => {
  const code = example("client", "function showFieldErrors");
  class HTMLElement {
    attributes = new Map([["aria-describedby", "city-help city-error"]]);
    setAttribute(name, value) { this.attributes.set(name, value); }
    removeAttribute(name) { this.attributes.delete(name); }
    focus() { this.focused = true; }
  }
  const input = new HTMLElement();
  const hint = { dataset: { errorFor: "city" } };
  const form = {
    elements: { namedItem: field => field === "city" ? input : null },
    querySelectorAll: () => [hint],
  };
  const summary = {};
  const render = runInNewContext(code + "\nshowFieldErrors", {
    HTMLElement, summary, message: error => error.code, t: key => key,
  });
  render(form, { fields: [{ field: "city", reason: "required" }, { field: "lines[", reason: "unknown" }] });
  assert.equal(summary.textContent, "field.reason.unknown");
  assert.equal(hint.textContent, "field.reason.required");
  assert.equal(input.attributes.get("aria-invalid"), "true");
  assert.ok(input.focused);
  render(form, { code: "timeout", fields: [] });
  assert.equal(summary.textContent, "timeout");
  assert.equal(hint.textContent, "");
  assert.equal(input.attributes.has("aria-invalid"), false);
  assert.equal(input.attributes.get("aria-describedby"), "city-help city-error");
});

test("out-of-order results cannot overwrite a newer order or an unmounted view", async () => {
  const code = example("client", "function mountOrder");
  const updates = [];
  const pending = new Map();
  const mount = runInNewContext(code + "\nmountOrder", {
    AbortController,
    orders: {
      get(id, { signal }) {
        return new Promise((resolve, reject) => pending.set(id, { signal, resolve, reject }));
      },
    },
    show: id => updates.push(id), showError: failure => updates.push(failure.kind),
  });
  const first = mount();
  const second = mount();
  const loads = [first.load("a"), first.load("b"), second.load("c"), first.load("d")];
  assert.equal(pending.get("c").signal.aborted, false);
  second.dispose();
  for (const key of ["a", "b", "c"]) assert.ok(pending.get(key).signal.aborted);
  pending.get("d").resolve("d");
  pending.get("a").resolve("a");
  pending.get("b").reject({ kind: "offline" });
  pending.get("c").resolve("c");
  await Promise.all(loads);
  assert.deepEqual(updates, ["d"]);
});

test("the help client sends only named topics to the Go Wails service", async () => {
  assert.match(binding("HelpTopic"), /"orders" \| "privacy"/);
  const code = example("client", "const help =") + "\n" + example("views", "ordersHelp.onclick");
  const ordersHelp = {};
  const privacyHelp = {};
  const calls = [];
  runInNewContext(code, {
    ordersHelp, privacyHelp, showError: assert.fail,
    call: async fn => fn(),
    OpenHelp: async topic => { calls.push(topic); },
  });
  await ordersHelp.onclick();
  await privacyHelp.onclick();
  assert.deepEqual(calls, ["orders", "privacy"]);
});

test("a lost cancellation response can retry only the status read", async () => {
  const code = example("views", "async function reconcileCancellation");
  const cancelButton = {};
  const row = { id: "order-1", status: "placed" };
  let actual = "placed";
  let sent = 0;
  let reads = 0;
  let retry;
  let pending = false;
  runInNewContext(code, {
    row, cancelButton,
    showPending() { pending = true; },
    renderRow() { pending = false; },
    showStatusRetry(callback) { retry = callback; },
    orders: {
      async cancel() {
        sent++;
        actual = "cancelled";
        throw { kind: "timeout" };
      },
      async get(id, options) {
        assert.equal(id, row.id);
        assert.ok(options.fresh);
        if (++reads === 1) throw { kind: "offline" };
        return { status: actual };
      },
    },
  });
  await Promise.all([cancelButton.onclick(), cancelButton.onclick()]);
  assert.ok(pending && cancelButton.disabled);
  await retry();
  assert.equal(row.status, "cancelled");
  assert.equal(pending, false);
  assert.equal(cancelButton.disabled, true);
  assert.equal(sent, 1);
  assert.equal(reads, 2);
});

test("unmount cancels Wails EventsOn subscriptions and ignores late events", () => {
  const code = example("views", "function mountOrderList(): () => void") + "\nmountOrderList";
  let handler;
  let stopped = 0;
  let patched = 0;
  let notices = 0;
  const mount = runInNewContext(code, {
    AbortController,
    window: { addEventListener() {} },
    layout() {},
    EventsOn(_, cb) { handler = cb; return () => { stopped++; }; },
    patchRow() { patched++; },
    showNotice() { notices++; },
    t: key => key,
  });
  const dispose = mount();
  handler({});
  dispose();
  dispose();
  handler({});
  assert.equal(stopped, 1);
  assert.equal(patched, 1);
  assert.equal(notices, 0);
});

test("highlighting keeps Unicode offsets and treats search text literally", () => {
  const highlight = runInNewContext(example("client", "function highlight(") + "\nhighlight", {
    document: { createElement(tag) { assert.equal(tag, "mark"); return {}; } },
  });
  for (const [input, term, expected] of [
    ["İAB", "a", ["A"]], ["<b>...</b>", ".", [".", ".", "."]], ["(abc)", "(", ["("]],
    ["café", "", []], ["A😀a", "a", ["A", "a"]],
  ]) {
    const nodes = [];
    highlight({ append(x) { nodes.push(x); }, replaceChildren() { nodes.length = 0; } }, input, term);
    assert.deepEqual(nodes.filter(x => typeof x !== "string").map(x => x.textContent), expected);
    assert.equal(nodes.map(x => x.textContent ?? x).join(""), input);
  }
});

test("desktop security CSP forbids unsafe-eval and remote scripts", () => {
  const security = readFileSync(new URL("../skills/go-desktop/references/security.md", import.meta.url), "utf8");
  const cspMatch = security.match(/content="(default-src 'self'[^"]+)"/);
  assert.ok(cspMatch, "expected strict CSP meta tag in go-desktop/references/security.md");
  const csp = cspMatch[1];
  assert.ok(csp.includes("script-src 'self'"));
  assert.ok(csp.includes("object-src 'none'"));
  assert.ok(!csp.includes("unsafe-eval"));
  assert.ok(!csp.includes("https://"));
});
