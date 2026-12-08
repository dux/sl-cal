package code

import (
	"slices"

	"github.com/dux/sl-cal/lux"
)

// Space holds tasks and the users who share them. Sign-in gives every user one of their own.
type Space struct {
	lux.Record `table:"spaces"`

	Name     string   `db:"name" lux:"required,max=100" doc:"space name"`
	UserRefs []string `db:"user_refs" lux:"readonly" doc:"refs of the users who share the space"`
}

type spaceJSON struct {
	Ref      string   `json:"ref"`
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	UserRefs []string `json:"user_refs"`
}

// spaceFullJSON adds the users, in the order of user_refs.
type spaceFullJSON struct {
	spaceJSON
	Users []userJSON `json:"users"`
}

func (s *Space) json() spaceJSON {
	return spaceJSON{Ref: s.Ref, Name: s.Name, Path: s.Path(), UserRefs: orEmpty(s.UserRefs)}
}

func (s *Space) Short(*lux.Ctx) (any, error) { return s.json(), nil }

func (s *Space) Full(c *lux.Ctx) (any, error) {
	users, err := lux.Load[User](c, s.UserRefs)
	if err != nil {
		return nil, err
	}
	out := spaceFullJSON{spaceJSON: s.json(), Users: []userJSON{}}
	for _, ref := range s.UserRefs {
		if u := users[ref]; u != nil {
			out.Users = append(out.Users, u.json())
		}
	}
	return out, nil
}

// Can: the space's users read it; spaces are written by sign-in only so far.
func (s *Space) Can(c *lux.Ctx, a lux.Action) error {
	switch {
	case c.UserRef() == "":
		return lux.Unauthorized("log in first")
	case a == lux.Read && slices.Contains(s.UserRefs, c.UserRef()):
		return nil
	}
	return lux.Forbidden("not your space")
}

// Path is the space's task list.
func (s *Space) Path() string { return "/spaces/" + s.Ref }

// defaultSpace is the first space the user created: the one sign-in made for them.
func defaultSpace(c *lux.Ctx, userRef string) (*Space, error) {
	s, err := lux.Select[Space](c).Where("creator_ref = ?", userRef).OrderBy("created_at").First()
	if err == nil && s == nil {
		return nil, lux.NotFound("you have no space")
	}
	return s, err
}
