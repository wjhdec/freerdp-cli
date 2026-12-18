package api

import (
	"errors"
	"testing"
)

func withFakeIME(t *testing.T) (switched, restored *int) {
	t.Helper()
	s, r := new(int), new(int)
	old := switchToEnglishIME
	switchToEnglishIME = func() (func(), error) {
		*s++
		return func() { *r++ }, nil
	}
	t.Cleanup(func() { switchToEnglishIME = old })
	return s, r
}

func TestEnglishIMEHoldSharesOneSwitch(t *testing.T) {
	switched, restored := withFakeIME(t)
	s := &Service{}

	if w := s.holdEnglishIME("a", true); w != "" {
		t.Fatalf("unexpected warning: %s", w)
	}
	if w := s.holdEnglishIME("b", true); w != "" {
		t.Fatalf("unexpected warning: %s", w)
	}
	if *switched != 1 {
		t.Fatalf("switch calls = %d, want 1", *switched)
	}

	s.releaseEnglishIME("a")
	if *restored != 0 {
		t.Fatal("layout restored while another session still holds it")
	}
	s.releaseEnglishIME("b")
	if *restored != 1 {
		t.Fatalf("restore calls = %d, want 1", *restored)
	}
	if s.imeRestore != nil {
		t.Fatal("restore function should be cleared")
	}
}

func TestEnglishIMEDisabledDoesNothing(t *testing.T) {
	switched, restored := withFakeIME(t)
	s := &Service{}

	if w := s.holdEnglishIME("a", false); w != "" {
		t.Fatalf("unexpected warning: %s", w)
	}
	s.releaseEnglishIME("a")
	if *switched != 0 || *restored != 0 {
		t.Fatalf("switch = %d restore = %d, want 0/0", *switched, *restored)
	}
}

func TestEnglishIMEFailureWarns(t *testing.T) {
	old := switchToEnglishIME
	switchToEnglishIME = func() (func(), error) { return nil, errors.New("boom") }
	t.Cleanup(func() { switchToEnglishIME = old })

	s := &Service{}
	if w := s.holdEnglishIME("a", true); w == "" {
		t.Fatal("a failed switch must produce a warning")
	}
	if len(s.imeSessions) != 0 || s.imeRestore != nil {
		t.Fatalf("failed switch must not be remembered: %+v", s)
	}
}

func TestEnglishIMEReleaseAll(t *testing.T) {
	_, restored := withFakeIME(t)
	s := &Service{}
	_ = s.holdEnglishIME("a", true)
	_ = s.holdEnglishIME("b", true)

	s.releaseAllEnglishIME()
	if *restored != 1 {
		t.Fatalf("restore calls = %d, want 1", *restored)
	}
	if s.imeRestore != nil || len(s.imeSessions) != 0 {
		t.Fatalf("state not cleared: %+v", s)
	}
}
