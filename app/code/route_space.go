package code

import (
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/dux/lux-go/lux"
)

// filterUser is the user a space page shows the tasks of: ?u=, a user ref of the space; "" for
// all tasks.
func filterUser(c *lux.Ctx, space *Space) string {
	if ref := c.R.URL.Query().Get("u"); slices.Contains(space.UserRefs, ref) {
		return ref
	}
	return ""
}

// spaceTasksPage is the space's task list.
func spaceTasksPage(c *lux.Ctx) error {
	if c.UserRef() == "" {
		return loginWall(c, http.StatusUnauthorized)
	}
	space, err := lux.Find[Space](c, c.Param("ref"))
	if err != nil {
		return err
	}
	user := filterUser(c, space)
	tasks, err := spaceTasks(c, space, user)
	if err != nil {
		return err
	}
	return renderSpace(c, space, "tasks", user, tasks, nil)
}

// spaceCalendarPage is the month ?m=2006-01 (default: this month) of the space's calendar.
func spaceCalendarPage(c *lux.Ctx) error {
	if c.UserRef() == "" {
		return loginWall(c, http.StatusUnauthorized)
	}
	space, err := lux.Find[Space](c, c.Param("ref"))
	if err != nil {
		return err
	}
	month, err := time.Parse("2006-01", c.R.URL.Query().Get("m"))
	if err != nil {
		now := time.Now().UTC()
		month = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	// the grid shows 6 weeks from the Monday on or before the 1st; a day more on each side covers
	// the viewer's time zone
	user := filterUser(c, space)
	tasks, err := spaceTasks(c, space, user, month.AddDate(0, 0, -8), month.AddDate(0, 0, 44))
	if err != nil {
		return err
	}
	return renderSpace(c, space, "calendar", user, tasks, map[string]any{"month": month.Format("2006-01")})
}

// daysPast and daysAhead bound the days page: its Past column reaches daysPast days back, its
// Future column daysAhead days ahead.
const (
	daysPast  = 14
	daysAhead = 30
)

// spaceDaysPage is the space's tasks in day columns: past, yesterday, today, tomorrow, future.
func spaceDaysPage(c *lux.Ctx) error {
	if c.UserRef() == "" {
		return loginWall(c, http.StatusUnauthorized)
	}
	space, err := lux.Find[Space](c, c.Param("ref"))
	if err != nil {
		return err
	}
	// a day more on each side covers the viewer's time zone; the browser picks the columns
	today := time.Now().UTC().Truncate(24 * time.Hour)
	user := filterUser(c, space)
	tasks, err := spaceTasks(c, space, user, today.AddDate(0, 0, -daysPast-1), today.AddDate(0, 0, daysAhead+2))
	if err != nil {
		return err
	}
	return renderSpace(c, space, "days", user, tasks, nil)
}

// renderSpace answers a space page: the header with tab active and the filter user (a ref, "" for
// all), then the tab's component on the space's full export, the task shorts and extra.
func renderSpace(c *lux.Ctx, space *Space, tab, user string, tasks []*Task, extra map[string]any) error {
	full, err := space.Export(c, true)
	if err != nil {
		return err
	}
	shorts, err := lux.ExportList(c, tasks, false)
	if err != nil {
		return err
	}
	me, err := lux.CurrentUser[User](c).Export(c, false)
	if err != nil {
		return err
	}
	props := map[string]any{"space": full, "tasks": shorts}
	maps.Copy(props, extra)
	c.Var["header"] = map[string]any{"app_name": appName, "space": full, "tab": tab, "user": me, "filter": user}
	c.Var["props"] = props
	c.Var["title"] = space.Name
	return c.Render("main/spaces/" + tab)
}
