package code

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dux/sl-cal/lux"
	"github.com/dux/sl-cal/lux/ptr"
)

// Firebird keeps long Unicode text and UTC times, refuses a stale update and a duplicate email,
// rolls back a failed transaction and migrates twice.
func TestFirebirdPersistence(t *testing.T) {
	ta := newTestApp(t)
	ana := ta.user("ana@example.com")
	space := ta.space(ana)
	at := time.Date(2026, 12, 8, 8, 31, 4, 123400000, time.UTC)
	// This exceeds Firebird's SQL literal size while remaining below the app's character limit.
	description := strings.Repeat("Čž東京'", 3000)
	task := ta.task(ana, space, "Unicode Čž 東京", func(task *Task) {
		task.Description, task.StartAt = &description, &at
		task.Tags = []string{"work", "život"}
		task.UserRefs = []string{ana.Ref}
	})
	loaded, err := lux.Find[Task](ta.session(ana), task.Ref)
	if err != nil {
		t.Fatal(err)
	}
	if ptr.Val(loaded.Description) != description || loaded.StartAt == nil || !loaded.StartAt.Equal(at) {
		t.Fatal("long Unicode description or UTC timestamp did not round-trip")
	}
	stale, err := lux.Find[Task](ta.session(ana), task.Ref)
	if err != nil {
		t.Fatal(err)
	}
	loaded.StatusSID = "doing"
	if err := ta.session(ana).Update(loaded); err != nil {
		t.Fatal(err)
	}
	stale.Name = "Stale edit"
	var conflict *lux.Error
	if err := ta.session(ana).Update(stale); !errors.As(err, &conflict) || conflict.Status != 409 {
		t.Fatalf("stale update = %v, want conflict", err)
	}

	err = lux.Tx(ta.session(ana), func(c *lux.Ctx) error {
		if err := c.Create(&Task{SpaceRef: space.Ref, Name: "Rolled back"}); err != nil {
			return err
		}
		return errors.New("abort")
	})
	if err == nil {
		t.Fatal("rollback returned no error")
	}
	count, err := lux.Select[Task](ta.sys()).Where("name = ?", "Rolled back").Count()
	if err != nil || count != 0 {
		t.Fatalf("rollback: count=%d, err=%v", count, err)
	}
	duplicate := &User{Name: "Duplicate", Email: ana.Email}
	var invalid *lux.Error
	if err := ta.sys().Create(duplicate); !errors.As(err, &invalid) || invalid.Fields["email"] == "" {
		t.Fatalf("duplicate email = %v, want field error", err)
	}
	if err := ta.Migrate(t.Context()); err != nil {
		t.Fatal("repeat migrate:", err)
	}
	if err := ta.session(ana).Delete(loaded); err != nil {
		t.Fatal(err)
	}
	if _, err := lux.Find[Task](ta.session(ana), task.Ref); !isNotFound(err) {
		t.Fatalf("deleted task: %v", err)
	}
}
