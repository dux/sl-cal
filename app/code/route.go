package code

import (
	"net/http"
	"net/url"

	"github.com/dux/sl-cal/lux"
	"github.com/dux/sl-cal/lux/asset"
)

// publicDir holds the static files (the asset bundle, the favicon), served ahead of every route.
const publicDir = "public"

// registerRoutes wires every page: sign-in, the space's task list, calendar and days, the task
// dialog, the user profile with its LLM link and the LLM help and API (route_llm.go).
func registerRoutes(app *lux.App) {
	app.Before(serveAsset)
	app.Before(authenticateLLM)
	app.Funcs(viewFuncs(app))
	app.Get("/{$}", home)
	app.Get("/spaces/{ref}", spaceTasksPage)
	app.Get("/spaces/{ref}/calendar", spaceCalendarPage)
	app.Get("/spaces/{ref}/days", spaceDaysPage)
	app.Get("/tasks/{ref}/dialog", taskDialogPage)
	app.Get("/profile", profilePage)
	app.Get("/llm", llmHelp)
	registerLLMActions(app)
}

func serveAsset(c *lux.Ctx) error {
	asset.Serve(c.W, c.R, publicDir)
	return nil
}

// home is the sign-in page for a guest; a user goes on to their own space.
func home(c *lux.Ctx) error {
	if c.UserRef() == "" {
		return loginWall(c, http.StatusOK)
	}
	space, err := defaultSpace(c, c.UserRef())
	if err != nil {
		return err
	}
	return c.Redirect(space.Path())
}

// loginWall answers the sign-in page with status; AuthCog brings the browser back to this URL.
func loginWall(c *lux.Ctx, status int) error {
	c.Var["authcog_url"] = c.App.Config.Auth.Path + "?redirect_to=" + url.QueryEscape(c.R.URL.RequestURI())
	return c.RenderStatus(status, "main", "main/login")
}
