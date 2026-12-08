package code

import (
	"slices"
	"testing"
)

// The first sign-in gives the user their own space; later sign-ins add none.
func TestSignInCreatesSpace(t *testing.T) {
	ta := newTestApp(t)
	ana := ta.user("ana@example.com")
	ta.user("ana@example.com")

	var spaces []*Space
	if err := ta.sys().DB().NewSelect().Model(&spaces).Scan(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(spaces) != 1 {
		t.Fatalf("%d spaces after two sign-ins, want 1", len(spaces))
	}
	s := spaces[0]
	if s.CreatorRef != ana.Ref || !slices.Equal(s.UserRefs, []string{ana.Ref}) || s.Name != "My space" {
		t.Errorf("space = %+v, want Ana's own", s)
	}
}
