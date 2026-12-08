package code

import (
	"net/http"

	"github.com/dux/sl-cal/lux"
)

// taskDialogPage is the task in its dialog: the <task-dialog> on the task's full export, its
// space with the users and the tags the space uses. An XHR gets it without the layout.
func taskDialogPage(c *lux.Ctx) error {
	if c.UserRef() == "" {
		return loginWall(c, http.StatusUnauthorized)
	}
	task, err := lux.Find[Task](c, c.Param("ref"))
	if err != nil {
		return err
	}
	space, err := lux.Find[Space](c, task.SpaceRef)
	if err != nil {
		return err
	}
	taskFull, err := lux.Full(c, task)
	if err != nil {
		return err
	}
	spaceFull, err := lux.Full(c, space)
	if err != nil {
		return err
	}
	tags, err := spaceTags(c, space)
	if err != nil {
		return err
	}
	c.Var["props"] = map[string]any{"task": taskFull, "space": spaceFull, "tags_suggested": tags}
	c.Var["title"] = task.Name
	return c.RenderPage("main", "main/tasks/dialog")
}
