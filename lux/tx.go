package lux

import (
	"database/sql"
	"strconv"
)

type txState struct {
	tx         *sql.Tx
	savepoints int       // taken so far, for their names
	changes    *[]change // shared with nested transactions; the outermost one applies them
}

// change is one written object whose cache entries drop when the outermost transaction ends.
type change struct {
	name, ref string
	obj       Model // nil when the write had no object in memory
}

// DB is what queries on c run on: the transaction inside lux.Tx, else the app's database.
//
//	n, err := lux.Select[Todo](c).Where("list_ref = ?", ref).Count()
func (c *Ctx) DB() *Conn {
	if c.tx != nil {
		return &Conn{app: c.App, q: c.tx.tx}
	}
	return c.App.DB()
}

// Tx runs fn in one transaction: c.DB(), Find, Create, Update and Delete on the c given to fn all
// use it. fn returning an error or panicking rolls it back. A Tx inside a Tx is a savepoint.
//
//	err := lux.Tx(c, func(c *lux.Ctx) error {
//		if err := c.Create(list); err != nil {
//			return err
//		}
//		return c.Create(&Todo{ListRef: list.Ref, Title: "First"})
//	})
func Tx(c *Ctx, fn func(c *Ctx) error) error {
	ctx := c.Context()
	outermost := c.tx == nil
	inner := *c
	savepoint := ""
	if outermost {
		tx, err := c.App.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		inner.tx = &txState{tx: tx, changes: &[]change{}}
	} else {
		c.tx.savepoints++
		savepoint = "lux_sp" + strconv.Itoa(c.tx.savepoints)
		if _, err := c.DB().Exec(ctx, "SAVEPOINT "+savepoint); err != nil {
			return err
		}
	}
	changes := inner.tx.changes
	mark := len(*changes)

	committed := false
	defer func() {
		if !committed {
			if outermost {
				_ = inner.tx.tx.Rollback()
			} else {
				_, _ = inner.DB().Exec(ctx, "ROLLBACK TO SAVEPOINT "+savepoint)
			}
			// the objects written here hold state that was never saved: they still drop, but
			// get no fresh token when an outer transaction commits
			for i := mark; i < len(*changes); i++ {
				(*changes)[i].obj = nil
			}
		}
		if !outermost {
			return
		}
		// Exports built inside the transaction may hold its uncommitted state, so the written
		// objects drop after a commit and after a rollback alike.
		for _, ch := range *changes {
			c.App.dropCached(ch.name, ch.ref)
		}
		if committed {
			epoch := c.App.rows.Epoch()
			for _, ch := range *changes {
				if ch.obj != nil {
					ch.obj.record().epoch = epoch
				}
			}
		}
	}()
	if err := fn(&inner); err != nil {
		return err
	}
	if outermost {
		if err := inner.tx.tx.Commit(); err != nil {
			return err
		}
	} else if _, err := inner.DB().Exec(ctx, "RELEASE SAVEPOINT "+savepoint); err != nil {
		return err
	}
	committed = true
	return nil
}

// changed drops the cache entries of a written object now, or at the end of the transaction.
// obj, when given, is the written state, so its token moves past the drop.
func (c *Ctx) changed(name, ref string, obj Model) {
	if c.tx != nil {
		*c.tx.changes = append(*c.tx.changes, change{name: name, ref: ref, obj: obj})
		return
	}
	c.App.dropCached(name, ref)
	if obj != nil {
		obj.record().epoch = c.App.rows.Epoch()
	}
}
