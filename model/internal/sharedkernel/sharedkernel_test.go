package sharedkernel_test

import (
	"errors"
	"math"
	"testing"

	"example.com/model/internal/sharedkernel"
)

func TestBoundedTextCountsRunesAndRejectsBidi(t *testing.T) {
	got, err := sharedkernel.BoundedText("city", "  São  ", 3)
	if err != nil {
		t.Fatalf("BoundedText() err = %v, want nil", err)
	}
	if got != "São" {
		t.Errorf("BoundedText() = %q, want %q", got, "São")
	}

	_, err = sharedkernel.BoundedText("city", "São Paulo", 3)
	var ve sharedkernel.ValidationError
	if !errors.As(err, &ve) || ve.Reason != "too_long" {
		t.Errorf("too-long err = %v, want ValidationError(too_long)", err)
	}

	_, err = sharedkernel.BoundedText("city", "Lima\u202E", 20)
	if !errors.As(err, &ve) || ve.Reason != "invalid_characters" {
		t.Errorf("bidi err = %v, want ValidationError(invalid_characters)", err)
	}
}

func TestStaffCapabilityRequiresStaffOrAdmin(t *testing.T) {
	uid := sharedkernel.NewUserID()
	if _, err := sharedkernel.NewStaff(sharedkernel.Actor{ID: uid, Role: sharedkernel.RoleCustomer}); !errors.Is(err, sharedkernel.ErrNotStaff) {
		t.Errorf("NewStaff(customer) err = %v, want ErrNotStaff", err)
	}
	staff, err := sharedkernel.NewStaff(sharedkernel.Actor{ID: uid, Role: sharedkernel.RoleStaff})
	if err != nil || staff.IsZero() {
		t.Fatalf("NewStaff(staff) = (%v, %v), want valid capability", staff, err)
	}
	var zero sharedkernel.Staff
	if !zero.IsZero() {
		t.Error("zero Staff.IsZero() = false, want true")
	}
}

func TestCheckedMathDetectsOverflow(t *testing.T) {
	if _, err := sharedkernel.CheckedAddInt64(math.MaxInt64, 1); !errors.Is(err, sharedkernel.ErrOverflow) {
		t.Errorf("CheckedAddInt64 overflow err = %v, want ErrOverflow", err)
	}
	if _, err := sharedkernel.CheckedMulInt64(math.MaxInt64, 2); !errors.Is(err, sharedkernel.ErrOverflow) {
		t.Errorf("CheckedMulInt64 overflow err = %v, want ErrOverflow", err)
	}
	if _, err := sharedkernel.CheckedSubInt64(math.MinInt64, 1); !errors.Is(err, sharedkernel.ErrOverflow) {
		t.Errorf("CheckedSubInt64 underflow err = %v, want ErrOverflow", err)
	}
}

func FuzzParseUUID(f *testing.F) {
	f.Add("01936a1b-4c2d-7e8f-9a0b-1c2d3e4f5a6b")
	f.Add("")
	f.Add("not-a-uuid")
	f.Fuzz(func(t *testing.T, input string) {
		u, err := sharedkernel.ParseUUID(input)
		if err == nil {
			roundTrip, err2 := sharedkernel.ParseUUID(u.String())
			if err2 != nil || roundTrip != u {
				t.Fatalf("round-trip failed for %q: %v %v", input, roundTrip, err2)
			}
		}
	})
}
