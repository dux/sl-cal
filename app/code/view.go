package code

import (
	"encoding/json"
	"html/template"

	"github.com/dux/sl-cal/lux"
	"github.com/dux/sl-cal/lux/asset"
)

// viewFuncs are the template funcs of every view:
//
//	appName                     the product name
//	assetTag "app.js"           the bundle's <script>, versioned by its build
//	propsTag "task-list" props  a fez component with props as its data-props JSON
func viewFuncs(app *lux.App) template.FuncMap {
	return template.FuncMap{
		"appName":  func() string { return appName },
		"assetTag": func(name string) template.HTML { return template.HTML(asset.Tag(publicDir, name, app.Config.Dev())) },
		"propsTag": propsTag,
	}
}

func propsTag(tag string, props any) (template.HTML, error) {
	data, err := json.Marshal(props)
	if err != nil {
		return "", err
	}
	return template.HTML("<" + tag + ` data-props="` + template.HTMLEscapeString(string(data)) + `"></` + tag + ">"), nil
}
