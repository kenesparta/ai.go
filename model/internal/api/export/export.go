package export

import (
	"bufio"
	"bytes"
	"io"
	"iter"
	"strconv"
	"time"

	"example.com/model/internal/orders/application"
)

// CSVHeader is the fixed header line written before exported OrderSummary rows.
const CSVHeader = "id,status,total_cents,currency,line_count,placed_at\n"

// WriteCSVRow formats one OrderSummary into a reusable buffer without per-field fmt.Sprintf allocations (PRF-06).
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

// ExportCSV streams rows through a buffered writer reusing one row buffer and flushes explicitly (PRF-05, PRF-06, PRF-07).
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
