# HATEOAS for orders

## API-06 Filter actions

**Bad** — Render `confirm` for every placed order, then rely on the UI to hide the button for customers.

**Good** — Start with a view the caller may read. Take the live `sharedkernel.Actor` from authentication. Query `auth.Allowed` for each route permission, then filter against `OrderView.Status` and ownership. For the model's owner-scoped detail view, an actor with a different ID gets 404 before the builder runs.

| Owner's current role | Placed | Confirmed | Shipped or cancelled |
|---|---|---|---|
| Customer | cancel | cancel | no action |
| Staff or admin | cancel, confirm | cancel | no action |
| Invalid or disabled | deny access | deny access | deny access |

These are the advertised actions for the owner view. Staff can confirm another customer's order through the dedicated staff command. That permission does not grant a general read of the other customer's details. Shipping is message-driven and has no HTTP link.

Return permitted actions in catalog order. The permission matrix owns the role switch. The adapter maps each permission to its relation, method and target without exposing internal permission strings.

```go
func ownerActions(actor sharedkernel.Actor, view *application.OrderView) []auth.Permission {
	if actor.IsZero() || view == nil || view.ID.IsZero() || view.CustomerID != actor.ID {
		return nil
	}
	var candidates []auth.Permission
	switch view.Status {
	case domain.StatusPlaced:
		candidates = []auth.Permission{auth.PermOrderCancel, auth.PermOrderConfirm}
	case domain.StatusConfirmed:
		candidates = []auth.Permission{auth.PermOrderCancel}
	case domain.StatusShipped, domain.StatusCancelled:
		return nil
	default:
		return nil
	}
	var actions []auth.Permission
	for _, perm := range candidates {
		if auth.Allowed(actor.Role, perm) {
			actions = append(actions, perm)
		}
	}
	return actions
}
```

Table-test the cross product and a role change between reading and following a link. A stale action still passes through the real route permission, use case and domain transition checks.

## API-07 Test the wire

**Bad** — A Go map is ranged into a list of URLs. A client guesses POST from the suffix, and the test compares the expected URL to a second copy of the same format string.

**Good** — Append links in a fixed order, starting with `self` and `collection`. Use named Go string constants for registered relations and stable absolute relation URIs for extension relations in Link headers. Keep action metadata separate from the URL. If the media type supports forms, describe the method, target, content type and writable fields in the form, such as a HAL-FORMS template. A plain HAL link alone does not define an HTTP method.

For each action, create a fresh order fixture and exercise the returned target and method with `httptest.NewRequest` and the real router. Assert the matched pattern, intended response and stored transition. A redirect, method mismatch or login challenge fails the positive test. Submit a direct unauthorized request even when its link is absent.

## API-08 Keep navigation small

**Bad** — Wrap invoice bytes in base64 to add a link, concatenate the incoming Host into URLs or include a customer email in a pagination cursor.

**Good** — Keep the PDF unchanged. An authorized download can carry a `describedby` link to a published description. Use origin-relative targets from the catalog, or a configured origin when absolute URLs are required. For a page, include `next` only when another page exists and `prev` only when supported. Keep status, sort and limit in the generated query. Use `Header.Add` for separate Link values so pagination preserves discovery headers.

An opaque cursor must be safe to expose in URLs and logs. Never embed credentials or private fields, even encoded. Recheck current access when following the link.
