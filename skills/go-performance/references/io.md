# Streaming, buffers and I/O

Defaults that keep batch memory flat and syscalls low while writing Go code. Good examples come directly from `internal/api/export/export.go` and `internal/api/manifest/manifest.go`.

Contents:

- [PRF-05 Stream instead of collecting](#prf-05-stream-instead-of-collecting)
- [PRF-06 Reuse buffers in loops and preallocate](#prf-06-reuse-buffers-in-loops-and-preallocate)
- [PRF-07 Buffer I/O, check Flush and Close, and close HTTP bodies](#prf-07-buffer-io-check-flush-and-close-and-close-http-bodies)
- [Pitfalls](#pitfalls)

## PRF-05 Stream instead of collecting

Collecting every row of an export into `[]OrderSummary` and one CSV `string` scales RAM linearly with dataset size and OOM-kills workers on large accounts. Stream one item at a time (`iter.Seq2`, `pgx.Rows`, `bufio.Scanner`, `encoding/csv.Writer`), and bound both physical record counts (including duplicates) and bytes per record independently of deduplicated keys. Reject truncated records at the `io.LimitedReader` boundary rather than silently splitting one oversized line into two.

**Bad**: loads every row into memory and concatenates one giant string.

```go
rows, err := pool.Query(ctx, sqlListAll, owner)
if err != nil {
	return err
}
defer rows.Close()

var all []application.OrderSummary
for rows.Next() {
	var s application.OrderSummary
	if err := rows.Scan(&s.ID, &s.Status, &s.TotalCents); err != nil {
		return err
	}
	all = append(all, s) // 1,000,000 structs in RAM
}
var out strings.Builder
for _, s := range all {
	out.WriteString(fmt.Sprintf("%s,%s,%d\n", s.ID, s.Status, s.TotalCents)) // giant string + per-row alloc
}
return os.WriteFile(dstPath, []byte(out.String()), 0o600)
```

**Good**: stream via `iter.Seq2[application.OrderSummary, error]` into a buffered writer reusing one row buffer (`internal/api/export/export.go`).

```go
func ExportCSV(rows iter.Seq2[application.OrderSummary, error], dst io.Writer) (int64, error) {
	bw := bufio.NewWriterSize(dst, 32*1024)
	if _, err := bw.WriteString(CSVHeader); err != nil {
		return 0, err
	}
	var lineBuf bytes.Buffer
	lineBuf.Grow(128)

	var count int64
	for row, err := range rows {
		if err != nil {
			return count, err
		}
		WriteCSVRow(&lineBuf, row)
		if _, err := bw.Write(lineBuf.Bytes()); err != nil {
			return count, err
		}
		count++
	}
	if err := bw.Flush(); err != nil {
		return count, err
	}
	return count, nil
}
```

In the Postgres adapter, wrap `pgx.Rows` into an `iter.Seq2` that calls `defer rows.Close()`, yields each scanned row, and yields `rows.Err()` at the end (ADP-15). Run long exports on a dedicated query with a bounded statement timeout, never inside an interactive request transaction.

**Good**: stream untrusted line input with independent caps on total bytes (`io.LimitedReader`), line length (`bufio.Scanner.Buffer`) and physical record count (`internal/api/manifest/manifest.go`).

```go
func ReadManifest(r io.Reader) ([]domain.OrderID, error) {
	limited := &io.LimitedReader{R: r, N: MaxReadBytes + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 0, MaxLineBytes), MaxLineBytes)

	seen := make(map[domain.OrderID]struct{})
	var ids []domain.OrderID
	records := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		records++
		if records > MaxIDs {
			return nil, ErrTooManyRecords
		}
		id, err := domain.ParseOrderID(line)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return nil, ErrRecordTooLong
		}
		return nil, err
	}
	if limited.N == 0 {
		return nil, ErrManifestLimit
	}
	return ids, nil
}
```

`bufio.Scanner` handles LF, CRLF and a final record without a trailing newline, returns `bufio.ErrTooLong` instead of splitting an oversized line, and checking `limited.N == 0` catches inputs that exceed `MaxReadBytes`. Counting `records++` before deduplicating prevents a flood of repeated valid IDs from consuming unbounded CPU.

## PRF-06 Reuse buffers in loops and preallocate

`fmt.Sprintf` inside a row loop boxes arguments to `any`, parses format strings and allocates a fresh `string` every iteration. Reuse a `bytes.Buffer` with `Reset()` for repeated rows. A `strings.Builder` suits a single string and its reset drops storage. For streamed rows, format integers and timestamps with `strconv.AppendInt` and `time.Time.AppendFormat` into a small stack array, and preallocate slices and maps with `make([]T, 0, n)` or `make(map[K]V, n)` when the count is known and trusted.

**Bad**: `fmt.Sprintf` and repeated slice doubling on every row.

```go
func formatRows(rows []application.OrderSummary) []string {
	var lines []string // grows by doubling and copying
	for _, row := range rows {
		line := fmt.Sprintf("%s,%s,%d,%s,%d,%s\n",
			row.ID, row.Status, row.TotalCents, row.Currency, row.LineCount, row.PlacedAt.UTC().Format(time.RFC3339))
		lines = append(lines, line)
	}
	return lines
}
```

**Good**: reuse `buf` across rows and format numbers/timestamps into a stack `[32]byte` (`internal/api/export/export.go`).

```go
func WriteCSVRow(buf *bytes.Buffer, row application.OrderSummary) {
	buf.Reset()
	buf.WriteString(row.ID.String())
	buf.WriteByte(',')
	buf.WriteString(row.Status.String())
	buf.WriteByte(',')
	var num [32]byte
	buf.Write(strconv.AppendInt(num[:0], row.TotalCents, 10))
	buf.WriteByte(',')
	buf.WriteString(row.Currency.String())
	buf.WriteByte(',')
	buf.Write(strconv.AppendInt(num[:0], int64(row.LineCount), 10))
	buf.WriteByte(',')
	buf.Write(row.PlacedAt.UTC().AppendFormat(num[:0], time.RFC3339))
	buf.WriteByte('\n')
}
```

Never preallocate from an unvalidated client-supplied length (`make([]byte, req.Count)`): a forged count triggers OOM before reading one byte (VUL-38).

## PRF-07 Buffer I/O, check Flush and Close, and close HTTP bodies

Every unbuffered `(*os.File).Write` or `net.Conn.Write` makes a system call. A million 80-byte CSV rows make a million syscalls unless wrapped in `bufio.NewWriterSize`. A `bufio.Writer` never flushes automatically when it goes out of scope: omitting `bw.Flush()` silently drops up to 32 KiB at the end of the file. Similarly, check `f.Close()` on writable files (delayed write errors surface on `Close`), and close every HTTP response body (`bodyclose` linter, BP-14) so keep-alive connections return to the transport pool.

**Bad**: unbuffered writes, unchecked `Flush`/`Close`, and leaked HTTP response body.

```go
f, err := os.Create(dst)
if err != nil {
	return err
}
defer f.Close() // ignores write-flush error on close
for _, r := range rows {
	_, _ = f.Write([]byte(r.ID.String() + "\n")) // one syscall per row
}
resp, err := client.Do(req)
if err != nil {
	return err
}
// resp.Body never closed: leaks connection and goroutines (bodyclose)
return nil
```

**Good**: buffered writer with explicit `Flush()`, `Sync()`, checked `Close()`, and bounded HTTP body drain/close.

```go
func writeExportFile(path string, rows iter.Seq2[application.OrderSummary, error]) (retErr error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); retErr == nil {
			retErr = cerr
		}
	}()
	if _, err := export.ExportCSV(rows, f); err != nil { // flushes bufio.Writer inside ExportCSV
		return err
	}
	return f.Sync()
}

func notifyWebhook(ctx context.Context, client *http.Client, req *http.Request) error {
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook status %d", resp.StatusCode)
	}
	return nil
}
```

## Pitfalls

- Calling `ExportCSV` from a list query that already collected `pgx.Rows` into `[]OrderSummary` (PRF-05).
- Forgetting `buf.Reset()` inside the loop so each row appends to every prior row and grows quadratically (PRF-06).
- Using `bufio.Scanner` with default 64 KiB token limit on untrusted input without `io.LimitedReader` and explicit `MaxLineBytes`, or ignoring `scanner.Err()` (PRF-05).
- Returning a `bufio.Writer` without calling `Flush()` and checking its error, silently truncating the file tail (PRF-07).
- Skipping `resp.Body.Close()` on non-200 HTTP responses, exhausting the connection pool and leaking read/write goroutines (PRF-07, BP-14).
