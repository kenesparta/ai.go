# App runtime

Startup, wiring, configuration, structured logging, graceful shutdown and outbound HTTP for `internal/api`, `internal/worker` and their thin `cmd/*/main.go` entrypoints.

Contents:

1. [ADP-22 An app library, thin main, and use cases built once](#adp-22-an-app-library-thin-main-and-use-cases-built-once)
2. [ADP-23 One pool, pinged, with timeouts](#adp-23-one-pool-pinged-with-timeouts)
3. [ADP-24 Configuration from the environment](#adp-24-configuration-from-the-environment)
4. [ADP-25 One slog logger and an access log](#adp-25-one-slog-logger-and-an-access-log)
5. [ADP-26 Graceful shutdown](#adp-26-graceful-shutdown)
6. [ADP-27 One HTTP client, retries only when idempotent](#adp-27-one-http-client-retries-only-when-idempotent)
7. [Pitfalls](#pitfalls)

---

## ADP-22 An app library, thin main, and use cases built once

Put wiring, router construction and runtime lifecycle in `internal/api` (`config.go`, `startup.go`) so tests can import and boot the app directly. `cmd/api/main.go` only installs signal handling and `slog`, loads config, builds adapters and use cases once, opens a listener, and calls `api.Run`. Pass an injected `net.Listener` to `Run` so end-to-end tests bind `127.0.0.1:0`.

**Bad**: constructing use cases inside handlers and hardcoding `:8080` inside `main.go`.

```go
func placeOrderHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uc := application.NewPlaceOrder(pgstore.NewPgOrderRepository(pool), pgstore.NewPgCatalog(pool)) // per request
		// ...
	}
}
```

**Good**: `internal/api/startup.go` builds once; `cmd/api/main.go` stays thin.

```go
// internal/api/startup.go
type App struct {
	Handler           http.Handler
	ReadHeaderTimeout time.Duration
	ShutdownTimeout   time.Duration
}

func Build(cfg Config, deps httpapi.Dependencies) (*App, error) {
	if deps.Logger == nil {
		return nil, errors.New("logger is required")
	}
	csrf := http.NewCrossOriginProtection()
	router := httpapi.NewRouter(deps)
	handler := requestID(accessLog(deps.Logger, csrf.Handler(router)))
	return &App{
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ShutdownTimeout:   cfg.ShutdownTimeout,
	}, nil
}
```

In tests, bind a free loopback port and cancel the context to verify shutdown cleanly:

```go
var lc net.ListenConfig
ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
```

## ADP-23 One pool, pinged, with timeouts

Create one `*pgxpool.Pool` and one `*http.Client` at startup and share them across every adapter. Configure pool bounds and connect timeouts explicitly, and ping Postgres with a short timeout before accepting traffic so misconfigured DSNs fail fast at startup instead of on the first request. Configure `http.Server` with `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout` and `MaxHeaderBytes`.

**Bad**: opening a new pool per repository with default unbounded timeouts and no startup ping.

```go
func NewPgOrderRepository(ctx context.Context, dsn string) (*PgOrderRepository, error) {
	pool, err := pgxpool.New(ctx, dsn) // six repos = six pools; wrong DSN only fails on first request
	return &PgOrderRepository{pool: pool}, err
}
```

**Good**

```go
func OpenPool(ctx context.Context, dsn string, maxConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid database configuration") // never echo DSN credentials
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}
```

## ADP-24 Configuration from the environment

Layer `APP_*` environment variables over an optional config file opened from an explicit directory via `os.OpenRoot(rootDir)` — never cwd-relative paths (`os.Getwd`/`os.Chdir` are banned by `forbidigo`). Cap file reads with `io.LimitReader(f, MaxConfigBytes+1)`, decode into an unvalidated `rawConfig` struct checking any schema `version` field before validating into the runtime `Config`, redact secrets in `String()`/`GoString()`/`LogValue()` (SEC-13), and discard raw JSON parser text that might quote secret values (SEC-14). Ship a valid example config file and inject `getenv func(string) string` so tests stay parallel-safe without mutating process env (BP-27).

**Bad**: reading cwd-relative files, unwrapping missing env vars deep inside packages, and leaking parser errors.

```go
data, _ := os.ReadFile("./config.json") // depends on cwd; unbounded read
if err := json.Unmarshal(data, &cfg); err != nil {
	return Config{}, err // may quote secret lines in stderr
}
```

**Good**

```go
type rawConfig struct {
	Version    int    `json:"version"`
	ListenAddr string `json:"listen_addr"`
	DataDir    string `json:"data_dir"`
}

func LoadConfigFromDir(rootDir string, getenv func(string) string) (Config, error) {
	cfg := Config{
		ListenAddr:        "127.0.0.1:8080",
		ReadHeaderTimeout: 5 * time.Second,
		ShutdownTimeout:   15 * time.Second,
	}
	if rootDir != "" {
		root, err := os.OpenRoot(rootDir)
		if err != nil {
			return Config{}, fmt.Errorf("open config dir: %w", err)
		}
		defer func() { _ = root.Close() }()
		f, err := root.Open("config.json")
		if err == nil {
			defer func() { _ = f.Close() }()
			data, readErr := io.ReadAll(io.LimitReader(f, MaxConfigBytes+1))
			if readErr != nil || len(data) > MaxConfigBytes {
				return Config{}, ErrInvalidConfig
			}
			var raw rawConfig
			if decErr := json.Unmarshal(data, &raw); decErr != nil {
				// Retain only safe error category and byte offset; discard raw parser text (SEC-14).
				var syn *json.SyntaxError
				if errors.As(decErr, &syn) {
					return Config{}, fmt.Errorf("%w: syntax error at byte %d", ErrInvalidConfig, syn.Offset)
				}
				return Config{}, ErrInvalidConfig
			}
			if raw.Version != ConfigVersion {
				return Config{}, ErrUnsupportedConfigVersion
			}
			if raw.ListenAddr != "" {
				cfg.ListenAddr = raw.ListenAddr
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("open config.json: %w", err)
		}
	}
	if addr := getenv("APP_HTTP_ADDR"); addr != "" {
		cfg.ListenAddr = addr
	}
	if secret := getenv("APP_SIGNING_SECRET"); secret != "" {
		cfg.SigningSecret = []byte(secret)
	}
	return cfg, nil
}
```

## ADP-25 One slog logger and an access log

Configure one JSON `log/slog` logger in `cmd/api/main.go` writing to `os.Stderr` and pass it explicitly through `Dependencies`. Wrap the router with an outermost request-ID and access-log middleware recording `method`, `r.URL.Path` (never `r.URL.RawQuery` which may carry PII or tokens), `status`, `latency` and `request_id`. Keep `/health/live` free of external checks and reserve DB pings for `/health/ready`.

**Bad**: logging full URIs with query strings or using `fmt.Printf`.

```go
fmt.Printf("GET %s\n", r.RequestURI) // unstructured stdout, leaks query string PII
```

**Good**

```go
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func accessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		logger.InfoContext(r.Context(), "http request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path), // omits RawQuery
			slog.Int("status", sw.status),
			slog.Duration("latency", time.Since(start)),
			slog.String("request_id", RequestIDFromContext(r.Context())),
		)
	})
}
```

## ADP-26 Graceful shutdown

Listen for `os.Interrupt` and `syscall.SIGTERM` using `signal.NotifyContext` in `cmd/*/main.go`. On cancellation, stop accepting new connections and call `srv.Shutdown(shutdownCtx)` with a bounded `ShutdownTimeout` so in-flight transactions complete cleanly. Never call `os.Exit` outside `cmd/*/main.go` (`forbidigo`); use `run() error` so every `defer` executes before exiting.

**Bad**: `http.ListenAndServe` kills active requests mid-commit on `SIGTERM`.

```go
log.Fatal(http.ListenAndServe(":8080", router)) // drops in-flight requests and skips defers
```

**Good**

```go
func Run(ctx context.Context, ln net.Listener, app *App) error {
	srv := &http.Server{
		Handler:           app.Handler,
		ReadHeaderTimeout: app.ReadHeaderTimeout,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), app.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return <-errCh
	}
}
```

## ADP-27 One HTTP client, retries only when idempotent

Build one `*http.Client` at startup with explicit transport and request timeouts (for untrusted/webhook targets, use `outbound.NewSafeClient` with `net.Dialer.Control` SSRF checks; see `go-vuln-code`). Never call `http.Get`, `http.Post` or `http.DefaultClient` (`forbidigo`, `noctx`), always pass `ctx` via `http.NewRequestWithContext`, and always close `resp.Body` (`bodyclose`). Retry only idempotent calls (`GET` or idempotency-keyed `PUT`) on transient network/5xx errors with bounded exponential backoff, jitter, and `ctx.Done()` checks.

**Bad**: using `http.Get` (no timeout, no context) or retrying a non-idempotent charge `POST`.

```go
resp, err := http.Get(base + "/prices") // no ctx, no timeout, global DefaultClient
for range 5 {
	if r, err := client.Post(base+"/payments", "application/json", body); err == nil {
		_ = r.Body.Close()
		break // retried non-idempotent payment risks double charge
	}
}
```

**Good**

```go
func NewHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			MaxIdleConns:          50,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   3 * time.Second,
			ResponseHeaderTimeout: 5 * time.Second,
		},
	}
}
```

For a fixed, trusted catalog endpoint expecting JSON, validate each attempt before accepting the body. Use a positive client timeout. The standard transport handles gzip it negotiated itself. Reject remaining encodings. Bound decoded bytes even if Content-Length is small or unknown.

```go
func catalogResponse(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected catalog status %d", resp.StatusCode)
	}
	media, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || resp.Header.Get("Content-Encoding") != "" {
		return nil, errors.New("unexpected catalog representation")
	}
	const maxBytes = 1 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read catalog: %w", err)
	}
	if len(body) > maxBytes {
		return nil, errors.New("catalog response too large")
	}
	if !json.Valid(body) {
		return nil, errors.New("invalid catalog JSON")
	}
	return body, nil
}
```

Keep retry classification separate from parsing. This fixed endpoint permits retries only on the named transient statuses. For a provider with Retry-After, honor its lower bound within the remaining deadline or defer the attempt.

```go
func doIdempotentGet(ctx context.Context, client *http.Client, target string) ([]byte, error) {
	delay := 100 * time.Millisecond
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		switch resp.StatusCode {
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			if attempt == 3 || resp.Header.Get("Retry-After") != "" {
				return catalogResponse(resp)
			}
		default:
			return catalogResponse(resp)
		}
		if err := resp.Body.Close(); err != nil {
			return nil, fmt.Errorf("close catalog response: %w", err)
		}
		jitter := time.Duration(rand.Int64N(int64(delay / 2))) //nolint:gosec // retry jitter
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay + jitter):
		}
		delay *= 2
	}
}
```

Decode the complete response into the expected DTO and validate its shape, SKU membership, duplicates, currencies and values. Return `ErrOrderUnknownSKU` only for a valid reply whose contract identifies a missing product. Map transport failures and malformed upstream data to a safe infrastructure error. Keep raw bodies and credential-bearing URLs out of logs.

## Pitfalls

- Building `application.NewPlaceOrder` inside each handler or opening one `pgxpool.Pool` per repository wastes connections and leaks goroutines (ADP-22, ADP-23).
- Pinging Postgres inside `/health/live` causes orchestrators to restart healthy pods during a brief database failover (ADP-25).
- Calling `os.Setenv` in parallel config tests introduces races; pass `getenv` explicitly to `LoadConfigFromDir` (ADP-24, BP-27).
- Wrapping `http.ResponseWriter` without implementing `Unwrap() http.ResponseWriter` breaks `http.ResponseController` deadlines and flushing (ADP-25).
- Retrying a `POST /orders` or `POST /payments` on timeout without an idempotency key creates duplicate orders or charges (ADP-27).
