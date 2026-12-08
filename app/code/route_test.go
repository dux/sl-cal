package code

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// A guest gets the AuthCog button; a user lands in their space and sees its tasks, the calendar
// month around them, the day columns and the task dialog, each narrowed by ?u= to the tasks of a
// user of the space; another user is refused.
func TestPages(t *testing.T) {
	ta := newTestApp(t)
	ana := ta.user("ana@example.com")
	ta.user("bob@example.com")
	space := ta.space(ana)
	inMonth := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	nextYear := inMonth.AddDate(1, 0, 0)
	review := ta.task(ana, space, "Review budget", func(t *Task) { t.StartAt = &inMonth })
	ta.task(ana, space, "Plan holidays", func(t *Task) { t.StartAt = &nextYear })

	guest := ta.browser("")
	mustPage(t, "/", guest.Get(site+"/"), 200, "Sign in with AuthCog", "/authcog?redirect_to="+url.QueryEscape("/"))
	mustPage(t, space.Path(), guest.Get(site+space.Path()), 401, "Sign in with AuthCog")

	b := ta.browser("ana@example.com")
	if res := b.Get(site + "/"); res.Status != 302 || res.Location != space.Path() {
		t.Fatalf("GET / = %d to %q, want 302 to %s", res.Status, res.Location, space.Path())
	}
	mustPage(t, space.Path(), b.Get(site+space.Path()), 200, "<task-list", "<space-header", "Review budget", "Plan holidays")

	cal := b.Get(site + space.Path() + "/calendar?m=2026-12")
	mustPage(t, "calendar", cal, 200, "<task-calendar", "Review budget", "2026-12")
	if strings.Contains(cal.Body, "Plan holidays") {
		t.Error("the December calendar lists a task of the next year")
	}

	// ?u= keeps the tasks of that user of the space; a ref from outside it filters nothing
	ta.task(ana, space, "Errand of Ana", func(t *Task) { t.StartAt = &inMonth; t.UserRefs = []string{ana.Ref} })
	mine := b.Get(site + space.Path() + "/calendar?m=2026-12&u=" + ana.Ref)
	mustPage(t, "calendar of Ana", mine, 200, "Errand of Ana", "&#34;filter&#34;:&#34;"+ana.Ref)
	if strings.Contains(mine.Body, "Review budget") {
		t.Error("the calendar of Ana lists an unassigned task")
	}
	mustPage(t, "list of an outsider", b.Get(site+space.Path()+"?u=nobody"), 200, "Errand of Ana", "Review budget", "&#34;filter&#34;:&#34;&#34;")

	// the days page holds the last two weeks to the next month: yesterday's task, not one older
	yesterday, longAgo := time.Now().Add(-24*time.Hour), time.Now().Add(-20*24*time.Hour)
	ta.task(ana, space, "Water the plants", func(t *Task) { t.EndAt = &yesterday })
	ta.task(ana, space, "Old chore", func(t *Task) { t.StartAt = &longAgo })
	days := b.Get(site + space.Path() + "/days")
	mustPage(t, "days", days, 200, "<task-days", "Water the plants")
	if strings.Contains(days.Body, "Old chore") {
		t.Error("the days page lists a task of 20 days ago")
	}

	b.Header.Set("X-Requested-With", "XMLHttpRequest")
	dialog := b.Get(site + "/tasks/" + review.Ref + "/dialog")
	mustPage(t, "dialog", dialog, 200, "<task-dialog", "Review budget", "ana@example.com")
	if strings.Contains(dialog.Body, "<html") {
		t.Error("the dialog XHR got the layout")
	}

	bob := ta.browser("bob@example.com")
	if res := bob.Get(site + space.Path()); res.Status != 403 {
		t.Errorf("Bob on Ana's space = %d, want 403", res.Status)
	}
	if res := bob.API("lvh.me:3000", "task/create", `{"space_ref":"`+space.Ref+`","name":"Sneak in"}`); res.Status != 403 {
		t.Errorf("Bob creates in Ana's space = %d %s, want 403", res.Status, res.Body)
	}
	if res := b.API("lvh.me:3000", "task/create", `{"space_ref":"`+space.Ref+`","name":"Call Bob","start_at":"2026-12-09T08:00:00Z"}`); res.Status != 200 || !strings.Contains(res.Body, `"start_at":1796803200`) {
		t.Errorf("Ana creates a task = %d %s, want 200 with its start", res.Status, res.Body)
	}
}
