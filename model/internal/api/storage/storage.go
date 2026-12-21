package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"example.com/model/internal/orders/domain"
)

const MaxInvoiceBytes int64 = 10 << 20

var ErrFileTooLarge = errors.New("file exceeds maximum allowed size")

// InvoiceStore confines invoice file reads and writes inside an os.Root using typed InvoiceIDs (SEC-23).
type InvoiceStore struct {
	rootDir string
	root    *os.Root
}

// OpenInvoiceStore ensures dir exists with 0o700 permissions and opens an os.Root handle.
func OpenInvoiceStore(dir string) (*InvoiceStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &InvoiceStore{rootDir: dir, root: root}, nil
}

// Close closes the underlying os.Root directory handle.
func (s *InvoiceStore) Close() error {
	return s.root.Close()
}

func invoiceFilename(id domain.InvoiceID) string {
	return id.String() + ".pdf"
}

// ReadBounded reads at most maxBytes from the invoice file inside the confined os.Root (SEC-23, VUL-38).
func (s *InvoiceStore) ReadBounded(id domain.InvoiceID, maxBytes int64) ([]byte, error) {
	if id.IsZero() {
		return nil, errors.New("invoice_id is required")
	}
	if maxBytes <= 0 || maxBytes > MaxInvoiceBytes {
		maxBytes = MaxInvoiceBytes
	}
	f, err := s.root.Open(invoiceFilename(id))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrFileTooLarge
	}
	return data, nil
}

// WriteAtomic writes data to a private same-directory temporary file (0o600), syncs and atomically renames it (SEC-23).
func WriteAtomic(dir, filename string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	dst := filepath.Join(dir, filepath.Base(filename))
	if err := os.Rename(tmpName, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// WriteInvoice writes an invoice PDF atomically under its server-generated InvoiceID.
func (s *InvoiceStore) WriteInvoice(id domain.InvoiceID, data []byte) error {
	if id.IsZero() {
		return errors.New("invoice_id is required")
	}
	if int64(len(data)) > MaxInvoiceBytes {
		return ErrFileTooLarge
	}
	return WriteAtomic(s.rootDir, invoiceFilename(id), data)
}
