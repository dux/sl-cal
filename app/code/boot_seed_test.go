package code

import (
	"slices"
	"testing"
	"time"

	"github.com/dux/sl-cal/lux"
)

// The seed fills the first seed user's space with 100 tasks spread over the days around today,
// shared with Ana, Ivan and Luka, who also get tasks; a second run adds none.
func TestSeed(t *testing.T) {
	ta := newTestApp(t)
	for range 2 {
		if err := ta.Seed(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	dev, err := lux.FindBy[User](ta.sys(), "email", seedUsers[0].Email)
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

	for _, email := range []string{"ana@example.com", "ivan@example.com", "luka@example.com"} {
		u, err := lux.FindBy[User](ta.sys(), "email", email)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(space.UserRefs, u.Ref) || !assigned[u.Ref] {
			t.Errorf("%s: in the space %v, assigned %v; want both", email, slices.Contains(space.UserRefs, u.Ref), assigned[u.Ref])
		}
	}
}
