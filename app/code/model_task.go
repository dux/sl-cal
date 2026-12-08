package code

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/dux/lux-go/lux"
	"github.com/dux/lux-go/lux/ptr"
	"github.com/dux/lux-go/lux/text"
	"github.com/uptrace/bun"
)

// taskStatuses are the status_sid values in workflow order; the first is the default. Their
// labels live in the client (app/assets/js/task_view.js).
var taskStatuses = []string{"todo", "doing", "done"}

// taskPriorities are the priority_id values: 3 high, 2 normal (the default), 1 low.
var taskPriorities = []int{3, 2, 1}

// Task is a piece of work in a space, with the time it starts and the time it has to be done.
type Task struct {
	bun.BaseModel `bun:"table:tasks"`
	lux.Record

	SpaceRef     string     `bun:"space_ref" lux:"required,immutable" doc:"ref of the space"`
	Name         string     `bun:"name" lux:"required,max=255" doc:"task name"`
	Description  *string    `bun:"description" lux:"max=20000" doc:"markdown description"`
	StatusSID    string     `bun:"status_sid" lux:"max=10" doc:"todo (default), doing or done"`
	PriorityID   int        `bun:"priority_id" doc:"3 high, 2 normal (default), 1 low"`
	UserRefs     []string   `bun:"user_refs,array" doc:"assigned users, all users of the space"`
	Tags         []string   `bun:"tags,array" doc:"labels"`
	SubTasksData *string    `bun:"sub_tasks_data" lux:"max=10000" doc:"JSON list of sub-tasks: [{n: name, c: done}]"`
	StartAt      *time.Time `bun:"start_at" doc:"when the work starts, RFC 3339"`
	EndAt        *time.Time `bun:"end_at" doc:"when the work has to be finished, RFC 3339"`
}

// Indexes serves the list and the calendar: a space's tasks by start.
func (*Task) Indexes() []lux.Index {
	return []lux.Index{{Columns: []string{"space_ref", "start_at"}}}
}

type taskJSON struct {
	Ref        string   `json:"ref"`
	SpaceRef   string   `json:"space_ref"`
	Name       string   `json:"name"`
	StatusSID  string   `json:"status_sid"`
	PriorityID int      `json:"priority_id"`
	UserRefs   []string `json:"user_refs"`
	Tags       []string `json:"tags"`
	StartAt    *int64   `json:"start_at"`
	EndAt      *int64   `json:"end_at"`
	CreatedAt  int64    `json:"created_at"`
	UpdatedAt  int64    `json:"updated_at"`
}

// taskFullJSON adds the long fields the task dialog edits.
type taskFullJSON struct {
	taskJSON
	Description string          `json:"description"`
	SubTasks    json.RawMessage `json:"sub_tasks"`
}

func (t *Task) json() taskJSON {
	return taskJSON{
		Ref: t.Ref, SpaceRef: t.SpaceRef, Name: t.Name, StatusSID: t.StatusSID, PriorityID: t.PriorityID,
		UserRefs: orEmpty(t.UserRefs), Tags: orEmpty(t.Tags), StartAt: ptr.Unix(t.StartAt), EndAt: ptr.Unix(t.EndAt),
		CreatedAt: t.CreatedAt.Unix(), UpdatedAt: t.UpdatedAt.Unix(),
	}
}

func (t *Task) Short(*lux.Ctx) (any, error) { return t.json(), nil }

func (t *Task) Export(c *lux.Ctx, full bool) (any, error) {
	if full {
		return t.Full(c)
	}
	return t.Short(c)
}

func (t *Task) Full(*lux.Ctx) (any, error) {
	subTasks := json.RawMessage("[]")
	if t.SubTasksData != nil {
		subTasks = json.RawMessage(*t.SubTasksData)
	}
	return taskFullJSON{taskJSON: t.json(), Description: ptr.Val(t.Description), SubTasks: subTasks}, nil
}

// Can: whoever reads the task's space does anything with its tasks.
func (t *Task) Can(c *lux.Ctx, _ lux.Action) error {
	_, err := lux.Find[Space](c, t.SpaceRef)
	return err
}

// BeforeSave trims the text, fills the defaults and keeps tags and assignees sorted and unique.
func (t *Task) BeforeSave(*lux.Ctx, lux.Action) error {
	t.Name = strings.TrimSpace(t.Name)
	t.Description = ptr.NonZero(strings.TrimSpace(ptr.Val(t.Description)))
	t.SubTasksData = ptr.NonZero(strings.TrimSpace(ptr.Val(t.SubTasksData)))
	if t.StatusSID == "" {
		t.StatusSID = taskStatuses[0]
	}
	if t.PriorityID == 0 {
		t.PriorityID = 2
	}
	t.Tags = text.SplitList(t.Tags)
	slices.Sort(t.Tags)
	t.UserRefs = text.SplitList(t.UserRefs)
	return nil
}

func (t *Task) Validate(c *lux.Ctx) error {
	if !slices.Contains(taskStatuses, t.StatusSID) {
		return lux.InvalidField("status_sid", "must be one of: "+strings.Join(taskStatuses, ", "))
	}
	if !slices.Contains(taskPriorities, t.PriorityID) {
		return lux.InvalidField("priority_id", "must be 3 (high), 2 (normal) or 1 (low)")
	}
	if t.StartAt != nil && t.EndAt != nil && t.EndAt.Before(*t.StartAt) {
		return lux.InvalidField("end_at", "must not be before the start")
	}
	if t.SubTasksData != nil {
		var list []struct {
			N string `json:"n"`
			C bool   `json:"c"`
		}
		if json.Unmarshal([]byte(*t.SubTasksData), &list) != nil {
			return lux.InvalidField("sub_tasks_data", "must be a JSON list of {n, c}")
		}
	}
	if len(t.UserRefs) == 0 {
		return nil
	}
	space, err := lux.LoadOne[Space](c, t.SpaceRef)
	if err != nil {
		return err
	}
	for _, ref := range t.UserRefs {
		if !slices.Contains(space.UserRefs, ref) {
			return lux.InvalidField("user_refs", "must be users of the space")
		}
	}
	return nil
}

// spaceTasks are the space's tasks, oldest first; user (a ref, "" for all) narrows them to the
// ones assigned to that user, between to the ones whose time (start to end, either alone) touches
// [from, to).
func spaceTasks(c *lux.Ctx, space *Space, user string, between ...time.Time) ([]*Task, error) {
	tasks := []*Task{}
	q := c.DB().NewSelect().Model(&tasks).Where("space_ref = ?", space.Ref)
	if user != "" && !c.App.IsFirebird() {
		q = q.Where("? = ANY(user_refs)", user)
	}
	if len(between) == 2 {
		q = q.Where("COALESCE(start_at, end_at) < ?", between[1]).Where("COALESCE(end_at, start_at) >= ?", between[0])
	}
	if err := q.OrderExpr("created_at").Scan(c.Context()); err != nil {
		return nil, err
	}
	if c.App.IsFirebird() && user != "" {
		tasks = slices.DeleteFunc(tasks, func(t *Task) bool { return !slices.Contains(t.UserRefs, user) })
	}
	return tasks, nil
}

// spaceTags are the tags the space's tasks use, sorted: the task dialog suggests them.
func spaceTags(c *lux.Ctx, space *Space) ([]string, error) {
	if c.App.IsFirebird() {
		tasks, err := spaceTasks(c, space, "")
		if err != nil {
			return nil, err
		}
		tags := []string{}
		for _, task := range tasks {
			tags = append(tags, task.Tags...)
		}
		slices.Sort(tags)
		return slices.Compact(tags), nil
	}
	tags := []string{}
	err := c.DB().NewSelect().TableExpr("tasks").ColumnExpr("DISTINCT unnest(tags) AS tag").
		Where("space_ref = ?", space.Ref).OrderExpr("tag").Scan(c.Context(), &tags)
	return tags, err
}
