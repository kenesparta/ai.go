# Publication and retirement

## API-13 Verify the inventory

**Bad** — A source file says the old route was deleted. A partner gateway still forwards it to a previous Go binary.

**Good** — Use the Go route catalog or a contract-first specification as the authority. For each operation record the audience, method, template, parameters, request and response fields, statuses, content types, stable problem codes and links. Keep transport documentation out of domain types.

- Exercise each registered operation through the actual router with `httptest`. Verify a successful response, expected denials, content types and required headers against the published contract. Include unknown paths and methods (ADP-06).
- Check 405 with `Allow` and account for HEAD on ServeMux GET routes. If offering route-specific OPTIONS, register it explicitly and verify its advertised methods. An OPTIONS response does not grant cross-origin access.
- Offer `describedby` links only to viewers entitled to see the description. Include events and versions in AsyncAPI when clients depend on them.
- Compare the catalog in both directions with deployment configuration or authorized route inventories for each host, environment, audience, version and gateway. Record each discrepancy, owner, access policy and evidence. Mark any unavailable deployment evidence as unverified.

## API-14 Check both directions

**Bad** — Rename `total_cents` in place, serialize it as a floating-point number or silently change which currency it describes.

**Good** — Keep the decimal string and its semantics. Add an optional field only after verifying older readers can ignore it. A strict Go decoder can reject added response fields. A closed status switch can also reject a new enum value.

| Test pair | What to check |
|---|---|
| Old client, new service | Original inputs retain defaults, successful payloads decode, existing problem codes still drive the right action |
| New client, old service | The client omits unsupported request fields until the server accepts them, and can tolerate a missing optional field |
| New client, new service | New features work, and the old path remains usable during transition |

For a breaking change use a distinct major path by default. Use negotiated media types only when URLs must stay stable, including correct `Vary`, caching and discovery behavior. Publish migration examples and a coexistence window before switching clients.

## API-15 Retire a resource

**Bad** — Set both date headers to a human-readable timestamp when one field changes. Remove the route from the spec and assume every deployment followed.

**Good** — For a deprecated order endpoint, set `Deprecation` to a structured date (`@` followed by Unix seconds). Link to the migration policy with `rel="deprecation"` and the replacement resource with `rel="successor-version"` when available. For a single field, document the field in the schema and migration guide to avoid implying the whole resource is retiring.

Only when the endpoint has a planned retirement time, add `Sunset` as an HTTP date using the UTC instant formatted with `http.TimeFormat`. Check it falls on or after deprecation. Keep the old behavior during the migration window. Track remaining callers without recording sensitive request data. After retirement, verify every gateway and deployed router against the agreed removal response, and update the inventory with the evidence.
