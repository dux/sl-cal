package code

import (
	"github.com/dux/lux-go/lux"
	"github.com/uptrace/bun"
)

// User is someone who signed in with AuthCog.
type User struct {
	bun.BaseModel `bun:"table:users"`
	lux.Record

	Name           string `bun:"name" lux:"max=100" doc:"display name"`
	Email          string `bun:"email" lux:"required,email,unique,readonly"`
	Avatar         string `bun:"avatar" doc:"avatar image URL"`
	SessionVersion int    `bun:"session_version" lux:"readonly"`
}

// userJSON is a user's export, also how spaces list their users.
type userJSON struct {
	Ref    string `json:"ref"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Avatar string `json:"avatar"`
}

func (u *User) json() userJSON {
	return userJSON{Ref: u.Ref, Name: u.Name, Email: u.Email, Avatar: u.Avatar}
}

func (u *User) Short(*lux.Ctx) (any, error) { return u.json(), nil }

func (u *User) Full(*lux.Ctx) (any, error) { return u.json(), nil }

func (u *User) Export(c *lux.Ctx, full bool) (any, error) { return u.json(), nil }

// Can: a user reads themselves; sign-in writes users, nobody else. Spaces show their users
// through lux.Load.
func (u *User) Can(c *lux.Ctx, a lux.Action) error {
	switch {
	case c.UserRef() == "":
		return lux.Unauthorized("log in first")
	case a == lux.Read && c.UserRef() == u.Ref:
		return nil
	}
	return lux.Forbidden("users are managed by sign-in")
}

// signIn runs as system after every AuthCog sign-in: the first one creates the user with their
// own space, later ones refresh the avatar. A name the user changed is kept.
func signIn(c *lux.Ctx, p lux.Profile) (*User, error) {
	u, err := lux.FindBy[User](c, "email", p.Email)
	if isNotFound(err) {
		u = &User{Name: p.Name, Email: p.Email, Avatar: p.Avatar}
		return u, lux.Tx(c, func(c *lux.Ctx) error {
			if err := c.Create(u); err != nil {
				return err
			}
			return c.Create(&Space{Record: lux.Record{CreatorRef: u.Ref}, Name: "My space", UserRefs: []string{u.Ref}})
		})
	}
	if err != nil {
		return nil, err
	}
	if u.Avatar == p.Avatar && (u.Name != "" || p.Name == "") {
		return u, nil
	}
	u.Avatar = p.Avatar
	if u.Name == "" {
		u.Name = p.Name
	}
	return u, c.Update(u)
}
