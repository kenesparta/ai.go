# Workers and CLIs

App packages that are not HTTP servers. A worker (`internal/worker` + `cmd/worker/main.go`) shares the same runtime structure as `internal/api` (`Build`/`Run`, config, `slog`, graceful shutdown; see `runtime.md`) with `consumer/` instead of `httpapi/`. A CLI (`internal/cli` + `cmd/cli/main.go`) uses `github.com/spf13/cobra` and wires its own local Postgres adapter to the same BC use cases — never importing `internal/api` (ARC-04).

Contents:

1. [ADP-20 Idempotent, bounded workers](#adp-20-idempotent-bounded-workers)
2. [ADP-21 Cobra CLIs](#adp-21-cobra-clis)
3. [Pitfalls](#pitfalls)

---

## ADP-20 Idempotent, bounded workers

Worker handlers are idempotent (via use-case idempotency like `ShipOrder`, or `(consumer, message_id)` in a shared `pgx.Tx`; see `outbox.md`), settle deliveries **only after the commit**, bound concurrent handlers with `errgroup.SetLimit(n)`, and dead-letter malformed or poison messages after bounded attempts instead of requeuing forever.

**Bad**: ack before commit, unbounded goroutines, logging raw payloads, infinite requeue.

```go
for delivery := range deliveries {
	_ = delivery.Ack(ctx) // crash after ack loses the message
	go func(d Delivery) { // unbounded goroutine fan-out (BP-13)
		var msg ParcelDispatchedV1
		if err := json.Unmarshal(d.Body, &msg); err != nil {
			logger.Error("bad body", slog.String("raw", string(d.Body))) // leaks raw payload
			_ = d.Nack(ctx, true) // hot infinite retry loop
		}
	}(delivery)
}
```

**Good**: pure outcome classification, bounded concurrency, panic recovery, clean drain on shutdown or settlement failure.

```go
type Outcome int

const (
	OutcomeAck Outcome = iota
	OutcomeRetry
	OutcomeDeadLetter
)

const maxDeliveryAttempts = 5

func HandleParcelDispatched(ctx context.Context, logger *slog.Logger, ship *application.ShipOrder, d Delivery) Outcome {
	var msg ParcelDispatchedV1
	if err := json.Unmarshal(d.Body, &msg); err != nil {
		// Unparsable messages cannot succeed on retry; never log raw body bytes.
		logger.WarnContext(ctx, "dead-lettering malformed message", slog.String("message_id", d.MessageID))
		return OutcomeDeadLetter
	}
	orderID, err := domain.ParseOrderID(msg.OrderID)
	if err != nil {
		return OutcomeDeadLetter
	}
	outcome, err := ship.Execute(ctx, application.ShipOrderCommand{
		OrderID:   orderID,
		ShippedAt: msg.DispatchedAt,
	})
	if err == nil && (outcome == application.ShipOutcomeApplied || outcome == application.ShipOutcomeAlreadyShipped) {
		return OutcomeAck
	}
	if (errors.Is(err, domain.ErrOrderInfrastructure) || errors.Is(err, domain.ErrOrderConflict)) && d.Attempts < maxDeliveryAttempts {
		return OutcomeRetry
	}
	logger.ErrorContext(ctx, "dead-lettering failed message",
		slog.String("message_id", d.MessageID),
		slog.Any("err", err),
	)
	return OutcomeDeadLetter
}
```

Run the receive loop with `errgroup.WithContext` and `g.SetLimit(concurrency)`. Validate `concurrency >= 1` up front, honor `ctx` cancellation on an idle `broker.Next(acceptCtx)` without dropping an already-received delivery, stop accepting new deliveries on the first settlement failure or recovered panic, and wait for all in-flight handlers to finish before returning:

```go
func RunWorker(ctx context.Context, logger *slog.Logger, broker Broker, ship *application.ShipOrder, concurrency int) error {
	if concurrency < 1 {
		return errors.New("worker concurrency must be >= 1")
	}
	g, groupCtx := errgroup.WithContext(ctx)
	g.SetLimit(concurrency)

	for {
		delivery, ok, err := broker.Next(groupCtx)
		if err != nil {
			if errors.Is(err, context.Canceled) && ctx.Err() != nil {
				break // clean shutdown on idle receive
			}
			return errors.Join(err, g.Wait())
		}
		if !ok {
			break
		}
		g.Go(func() (retErr error) {
			defer func() {
				if r := recover(); r != nil {
					retErr = fmt.Errorf("worker panic on %s: %v", delivery.MessageID, r)
				}
			}()
			// Use a non-canceled background context with a bounded deadline to settle an already-taken delivery.
			workCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			outcome := HandleParcelDispatched(workCtx, logger, ship, delivery)
			return broker.Settle(workCtx, delivery, outcome)
		})
	}
	return g.Wait()
}
```

## ADP-21 Cobra CLIs

Use `github.com/spf13/cobra` in `internal/cli` with a thin `cmd/cli/main.go`. Write command data to `cmd.OutOrStdout()` (`os.Stdout`) and logs (`slog.NewJSONHandler(os.Stderr, nil)`), progress lines, and child-process output to `cmd.ErrOrStderr()` (`os.Stderr`) whenever stdout may carry structured output (`--json`, hooks, pipes). Prompt interactively only when `!quiet && !jsonOut && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))` (`go test` often inherits a TTY on stdin, so checking stdin alone hangs tests!). Read secrets from `os.Getenv`, never CLI flags (visible in `ps` and shell history). Return `error` from `internal/cli`; only `cmd/cli/main.go` calls `os.Exit` (`forbidigo`) via `os.Exit(run())` so deferred cleanups finish first.

**Bad**: positional secret arg, logs mixed into stdout, prompting on stdin alone, and `os.Exit` inside library code.

```go
func runShipBad(args []string) {
	dsn := args[0] // secret leaks into shell history and ps output
	fmt.Println("connecting to", dsn) // breaks `--json` pipes and leaks password
	if term.IsTerminal(int(os.Stdin.Fd())) {
		// hangs under `go test` or `orders ship --json | jq`
	}
	os.Exit(1) // skips defers; forbidden outside cmd/*/main.go
}
```

**Good**: `internal/cli` returns errors, routes logs to stderr, separates `--json` output, and reports the use case's actual `ShipOutcome` (never echoing a submitted timestamp as stored on retry).

```go
type shipResult struct {
	OrderID string `json:"order_id"`
	Outcome string `json:"outcome"`
}

func WriteShipment(w io.Writer, orderID domain.OrderID, outcome application.ShipOutcome, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(w).Encode(shipResult{
			OrderID: orderID.String(),
			Outcome: string(outcome),
		})
	}
	_, err := fmt.Fprintf(w, "order %s %s\n", orderID.String(), outcome)
	return err
}

func isInteractive(quiet, asJSON bool, stdin, stdout *os.File) bool {
	return !quiet && !asJSON &&
		term.IsTerminal(int(stdin.Fd())) &&
		term.IsTerminal(int(stdout.Fd()))
}
```

Wire the Cobra command to the use case and pass `cmd.Context()` and `cmd.OutOrStdout()`:

```go
func NewRootCmd(ship *application.ShipOrder) *cobra.Command {
	var asJSON, quiet bool
	var atRaw string

	root := &cobra.Command{Use: "orders", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().BoolVar(&asJSON, "json", false, "emit machine-readable JSON on stdout")
	root.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "disable interactive prompts")

	shipCmd := &cobra.Command{
		Use:  "ship <order-id>",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			orderID, err := domain.ParseOrderID(args[0])
			if err != nil {
				return err
			}
			at, err := time.Parse(time.RFC3339, atRaw)
			if err != nil {
				return fmt.Errorf("invalid --at timestamp: %w", err)
			}
			outcome, err := ship.Execute(cmd.Context(), application.ShipOrderCommand{
				OrderID: orderID, ShippedAt: at.UTC(),
			})
			if err != nil {
				return err
			}
			return WriteShipment(cmd.OutOrStdout(), orderID, outcome, asJSON)
		},
	}
	shipCmd.Flags().StringVar(&atRaw, "at", "", "RFC 3339 UTC shipment instant")
	_ = shipCmd.MarkFlagRequired("at")
	root.AddCommand(shipCmd)
	return root
}
```

In `cmd/cli/main.go`, `run()` configures `slog` on `os.Stderr`, reads `APP_DATABASE_URL` via `os.Getenv`, opens a single `pgxpool.Pool` (`MaxConns = 1`), builds `internal/cli`'s own Postgres adapter and `application.NewShipOrder(repo)`, executes `root.ExecuteContext(ctx)`, and `main()` calls `os.Exit(1)` only after `run()` returns and defers have closed the pool.

## Pitfalls

- Importing `internal/api/pgstore` from `internal/cli` violates app isolation (ARC-04); give each app its own adapter wiring over the shared BC use cases.
- Updating `orders` with raw SQL inside a Cobra command bypasses domain invariants, revision checks and the outbox (ADP-21, APP-08).
- Printing "Done!" or child-process output to `os.Stdout` when `--json` is enabled corrupts downstream `jq` parsers (ADP-21).
- Requeuing every worker error turns a malformed message into an infinite CPU and broker spin loop (ADP-20).
- Ignoring `g.Wait()` errors or failing to bound `errgroup.SetLimit` lets panics and settlement failures vanish silently (ADP-20, BP-13).
