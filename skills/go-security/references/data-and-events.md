# Sensitive data, signed webhooks and alerts

## SEC-27 Trace sensitive copies

For each sensitive field record why it is needed, who can read it and when it is deleted. Include in-flight data, temporary files, telemetry, caches, exports, dead letters and backups. Omit unnecessary fields. Use authenticated TLS in transit and managed encryption at rest with separate key permissions. Confirm the retention period and recovery identity with the data owner. Test both recovery and expiry, including whether restoring a backup reintroduces deleted records. Passwords follow SEC-07.

**Bad** An authenticated invoice endpoint leaves a cacheable PDF containing a delivery address on a shared edge cache. Access to a backup also grants access to the decryption key.

**Good** Trace `domain.InvoiceID` from an owner-scoped lookup through the confined file read (SEC-23). Set `Cache-Control: no-store` before writing headers, then test the edge with two customers. Verify a storage-only identity cannot decrypt backups and verify the recovery identity can restore an unexpired copy.

## SEC-28 Authenticate webhook deliveries

Use the provider's verifier and configured endpoint key. Follow the exact signed message format, including signed metadata. Reject malformed or ambiguous credentials according to the protocol. Never log keys, signatures or bodies. Check a signed delivery timestamp against the sender's allowed skew in both directions. A retry may have a different timestamp.

**Bad** Re-encode the parsed manifest to check its signature, trust a carrier named by an unsigned header, or remember the delivery in a process-local map before accepting the shipment.

**Good** The carrier in this example signs just the raw manifest with HMAC-SHA256 and sends one hex digest. This adapter authenticates the body before parsing it. Validate the dedicated, high-entropy key at startup. Map a `*http.MaxBytesError` to 413 (ADP-06).

```go
func verifiedManifest(w http.ResponseWriter, r *http.Request, key []byte) ([]domain.OrderID, error) {
	values := r.Header.Values("X-Carrier-MAC")
	if len(key) == 0 || len(values) != 1 || len(values[0]) != 2*sha256.Size {
		return nil, auth.ErrUnauthenticated
	}
	signature, err := hex.DecodeString(values[0])
	if err != nil {
		return nil, auth.ErrUnauthenticated
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, manifest.MaxReadBytes))
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key)
	if _, err := mac.Write(raw); err != nil {
		return nil, err
	}
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return nil, auth.ErrUnauthenticated
	}
	return manifest.ReadManifest(bytes.NewReader(raw))
}
```

Bind the verified carrier to **every** order before granting authority to ship. The example format lacks a signed event ID and timestamp. An unsigned header cannot add either guarantee. Use the durable `ShipOrder` transition for an order shipped once (APP-20) and reconcile ambiguity against the carrier's authoritative state. For protocols with stable signed IDs, persist the sender-scoped ID atomically with the effect or durable work item (ADP-31). Acknowledge accepted work only after commit. Reject mismatched reuse.

Test altered bytes, oversized bodies, wrong carrier, retries after a failed commit and concurrent arrivals. After a successful commit, retry through a second replica and assert the stored shipping time stays unchanged and only one `OrderShipped` event exists.

## SEC-29 Verify alert delivery

Record redacted authentication outcomes, access denials, privilege changes and integrity failures via `slog` (ADP-25, SEC-14). Include an action, outcome, safe reason code, time, request ID and verified subject ID when available. Limit metric labels to bounded categories. Restrict access to the event sink. Required audit records have their own durability requirements (SEC-26).

**Bad** A status dashboard counts every 403 but no responder sees repeated rejected role grants.

**Good** Agree on a threshold, window, destination and responder action for denied `GrantRole` calls. Route synthetic events to a test receiver. Check below-threshold silence, timely delivery after threshold, safe correlation and absence of email or request text. Interrupt collection and verify a separate alert for missing telemetry. A failed sink must leave the authorization decision intact.
