package sharedkernel

const (
	DefaultPageLimit int32 = 50
	MaxPageLimit     int32 = 100
)

// PageRequest bounds offset pagination with validated Limit and Offset.
type PageRequest struct {
	limit  int32
	offset int32
}

// NewPageRequest validates and caps limit (default 50, max 100) and non-negative offset.
func NewPageRequest(limit, offset int32) (PageRequest, error) {
	if limit < 0 {
		return PageRequest{}, ValidationError{Field: "limit", Reason: "must_be_positive"}
	}
	if limit == 0 {
		limit = DefaultPageLimit
	}
	if limit > MaxPageLimit {
		limit = MaxPageLimit
	}
	if offset < 0 {
		return PageRequest{}, ValidationError{Field: "offset", Reason: "must_be_non_negative"}
	}
	return PageRequest{limit: limit, offset: offset}, nil
}

// Limit returns the bounded page size.
func (p PageRequest) Limit() int32 {
	if p.limit == 0 {
		return DefaultPageLimit
	}
	return p.limit
}

// Offset returns the non-negative starting offset.
func (p PageRequest) Offset() int32 { return p.offset }

// Page carries one snapshot page of items along with the total count.
type Page[T any] struct {
	Items []T
	Total int64
}
