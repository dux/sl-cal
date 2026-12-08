package code

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/dux/lux-go/lux"
	"github.com/dux/lux-go/lux/ptr"
)

// Only the users of a space read and write its tasks.
func TestTaskAccess(t *testing.T) {
	ta := newTestApp(t)
	ana, bob := ta.user("ana@example.com"), ta.user("bob@example.com")
	space := ta.space(ana)
	task := ta.task(ana, space, "Plan the week")

	if _, err := lux.Find[Task](ta.session(ana), task.Ref); err != nil {
		t.Errorf("Ana reads her task: %v", err)
	}
	_, err := lux.Find[Task](ta.session(bob), task.Ref)
	mustErr(t, err, "not your space")
	mustErr(t, ta.session(bob).Create(&Task{SpaceRef: space.Ref, Name: "Sneak in"}), "not your space")
}

// A task gets its defaults (a new task with a start lasts 30 minutes) and sorted unique tags; the
// rules refuse a finish before the start, unknown statuses and priorities, assignees from outside
// the space and broken sub-tasks.
func TestTaskRules(t *testing.T) {
	ta := newTestApp(t)
	ana, bob := ta.user("ana@example.com"), ta.user("bob@example.com")
	space := ta.space(ana)
	c := ta.session(ana)

	task := ta.task(ana, space, "  Write report  ", func(t *Task) {
		t.Tags = []string{"work", "q4", "work", " "}
		t.Description = ptr.NonZero("   ")
	})
	if task.Name != "Write report" || task.StatusSID != "todo" || task.PriorityID != 2 || task.Description != nil {
		t.Errorf("task = %q %q %d %v, want trimmed, todo, normal, no description", task.Name, task.StatusSID, task.PriorityID, task.Description)
	}
	if !slices.Equal(task.Tags, []string{"q4", "work"}) {
		t.Errorf("tags = %q, want [q4 work]", task.Tags)
	}

	start := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		field  string
		mutate func(*Task)
	}{
		{"end_at", func(t *Task) { t.StartAt, t.EndAt = &start, ptr.NonZero(start.Add(-time.Hour)) }},
		{"status_sid", func(t *Task) { t.StatusSID = "later" }},
		{"priority_id", func(t *Task) { t.PriorityID = 7 }},
		{"user_refs", func(t *Task) { t.UserRefs = []string{bob.Ref} }},
		{"sub_tasks_data", func(t *Task) { t.SubTasksData = ptr.NonZero("[{") }},
	}
	for _, tc := range cases {
		bad := &Task{SpaceRef: space.Ref, Name: "Bad " + tc.field}
		tc.mutate(bad)
		err := c.Create(bad)
		var e *lux.Error
		if !errors.As(err, &e) || e.Fields[tc.field] == "" {
			t.Errorf("%s: error = %v, want a field error on %s", tc.field, err, tc.field)
		}
	}

	ok := ta.task(ana, space, "Meeting", func(t *Task) {
		t.StartAt, t.EndAt, t.UserRefs = &start, ptr.NonZero(start.Add(time.Hour)), []string{ana.Ref}
		t.SubTasksData = ptr.NonZero(`[{"n":"agenda","c":true}]`)
	})
	if ok.UserRefs[0] != ana.Ref {
		t.Errorf("assignees = %q, want Ana", ok.UserRefs)
	}

	short := ta.task(ana, space, "Call", func(t *Task) { t.StartAt = &start })
	if want := start.Add(30 * time.Minute); short.EndAt == nil || !short.EndAt.Equal(want) {
		t.Errorf("end_at = %v, want %v", short.EndAt, want)
	}
}
