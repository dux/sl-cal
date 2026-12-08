package code

import (
	"slices"
	"testing"
	"time"

	"github.com/dux/lux-go/lux"
)

// Both demo owners get 100 tasks in their own default space, shared with every
// seed user. A second run adds no duplicates to either space.
func TestSeed(t *testing.T) {
	ta := newTestApp(t)
	for range 2 {
		if err := ta.Seed(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	for _, email := range seedSpaceOwners {
		t.Run(email, func(t *testing.T) { checkSeedSpace(t, ta, email) })
	}
}

func checkSeedSpace(t *testing.T, ta *testApp, ownerEmail string) {
	t.Helper()
	dev, err := lux.FindBy[User](ta.sys(), "email", ownerEmail)
	if err != nil {
		t.Fatal(err)
	}
	space := ta.space(dev)
	tasks, err := spaceTasks(ta.sys(), space, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != seedTaskCount {
		t.Fatalf("%d tasks after two seeds, want %d", len(tasks), seedTaskCount)
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)
	days := map[string]int{}
	assigned := map[string]bool{}
	for _, task := range tasks {
		for _, ref := range task.UserRefs {
			assigned[ref] = true
		}
		when := task.StartAt
		if when == nil {
			when = task.EndAt
		}
		if when == nil {
			days["none"]++
			continue
		}
		switch offset := int(when.Truncate(24*time.Hour).Sub(today).Hours()) / 24; {
		case offset < -1:
			days["past"]++
		case offset > 1:
			days["future"]++
		default:
			days[[]string{"yesterday", "today", "tomorrow"}[offset+1]]++
		}
	}
	want := map[string]int{"past": 20, "yesterday": 10, "today": 20, "tomorrow": 20, "future": 25, "none": 5}
	for day, n := range want {
		if days[day] != n {
			t.Errorf("%d tasks %s, want %d (all: %v)", days[day], day, n, days)
		}
	}

	for _, profile := range seedUsers {
		email := profile.Email
		u, err := lux.FindBy[User](ta.sys(), "email", email)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(space.UserRefs, u.Ref) || !assigned[u.Ref] {
			t.Errorf("%s: in the space %v, assigned %v; want both", email, slices.Contains(space.UserRefs, u.Ref), assigned[u.Ref])
		}
	}
}
