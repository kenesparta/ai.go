# Creational choices in Go

| Pattern | Evidence for using it | Go implementation and limit |
|---|---|---|
| Factory Method | The algorithm must let a caller decide which concrete value to construct. | Inject a constructor function at that point. An ordinary `NewCancelOrder` is a constructor. It needs no extensibility hook. |
| Abstract Factory | Several related products must work together and at least two complete families exist. | Wire a matched set of factories or a concrete bundle per backend in startup. Test incompatibilities. Keep driver types in the app. |
| Builder | Staged input makes partial assembly genuinely useful. | Keep intermediate state private and validate the final value. For a short parameter list use one constructor (BP-21). |
| Prototype | Repeated variants begin with a costly validated template. | Copy owned slices and maps and duplicate nested mutable values explicitly. Never copy a live mutex, pool or aggregate identity into a new entity. |
| Singleton | A resource needs one owner for a particular lifetime. | Construct once per app instance, inject the pointer and close after dependents stop. A package global makes independent tests share failures and state. |

## PAT-02 Construction and lifetime

**Bad** — Both calls can change the clock of the same live use case.

```go
var shared = application.NewPlaceOrder(
	fakes.NewInMemoryOrderRepository(), fakes.NewInMemoryCatalog(nil),
)

func withTime(now time.Time) *application.PlaceOrder {
	return shared.WithClock(func() time.Time { return now })
}
```

**Good** — In a test fixture, pin the optional clock before sharing the constructed use case. The caller owns the repository and catalog.

```go
func placementAt(
	repo application.OrderRepository, catalog application.Catalog, now time.Time,
) *application.PlaceOrder {
	return application.NewPlaceOrder(repo, catalog).WithClock(now.UTC)
}
```

A functional option is useful when several independent optional settings vary across callers. Apply options to a fresh private configuration initialized with documented defaults. Distinguish an omitted setting from a meaningful zero, define how duplicate options behave and reject incompatible combinations before opening resources. Keep required ports as constructor arguments. When configuration comes straight from the environment, validate a config struct at startup.

Test two independent constructions with different settings, invalid settings before any side effect and closure of already opened resources if a later constructor fails.
