package lux

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/nakagami/firebirdsql"
)

func (k *KV) fbSet(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if value == nil {
		value = []byte{}
	}
	err := fbRetry(ctx, func() error {
		_, err := k.firebird.ExecContext(ctx, "UPDATE OR INSERT INTO LUX_KV (KV_KEY, KV_VALUE, EXPIRES_AT) VALUES (?, ?, ?) MATCHING (KV_KEY)", key, value, now().Add(ttl))
		return err
	})
	if err == nil {
		k.sweep(ctx)
	}
	return err
}

func (k *KV) fbTake(ctx context.Context, key string) (value []byte, ok bool, err error) {
	err = fbRetry(ctx, func() error {
		value, ok = nil, false
		tx, err := k.firebird.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var expires time.Time
		err = tx.QueryRowContext(ctx, "SELECT KV_VALUE, EXPIRES_AT FROM LUX_KV WHERE KV_KEY = ? WITH LOCK", key).Scan(&value, &expires)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM LUX_KV WHERE KV_KEY = ?", key); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		ok = expires.After(now())
		if !ok {
			value = nil
		}
		return nil
	})
	return
}

func (k *KV) fbIncrUntil(ctx context.Context, key string, n int64, ttl time.Duration) (total int64, until time.Time, err error) {
	err = fbRetry(ctx, func() error {
		tx, err := k.firebird.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		var raw []byte
		err = tx.QueryRowContext(ctx, "SELECT KV_VALUE, EXPIRES_AT FROM LUX_KV WHERE KV_KEY = ? WITH LOCK", key).Scan(&raw, &until)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			total, until = n, now().Add(ttl)
			_, err = tx.ExecContext(ctx, "INSERT INTO LUX_KV (KV_KEY, KV_VALUE, EXPIRES_AT) VALUES (?, ?, ?)", key, []byte(strconv.FormatInt(total, 10)), until)
		case err != nil:
			return err
		default:
			if until.After(now()) {
				total, err = strconv.ParseInt(string(raw), 10, 64)
				if err != nil {
					return err
				}
				total += n
			} else {
				total, until = n, now().Add(ttl)
			}
			_, err = tx.ExecContext(ctx, "UPDATE LUX_KV SET KV_VALUE = ?, EXPIRES_AT = ? WHERE KV_KEY = ?", []byte(strconv.FormatInt(total, 10)), until, key)
		}
		if err != nil {
			return err
		}
		return tx.Commit()
	})
	if err == nil {
		k.sweep(ctx)
	}
	return
}

// Concurrent creates or updates can conflict in Firebird. Restart the entire short
// transaction so the retry gets a fresh snapshot; never retry unrelated errors.
func fbRetry(ctx context.Context, fn func() error) error {
	for attempt := 0; ; attempt++ {
		err := fn()
		var fb *firebirdsql.FbError
		if err == nil || attempt >= 7 || !errors.As(err, &fb) || (fb.SQLCode != -803 && fb.SQLCode != -913 && fb.SQLState != "40001") {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 5 * time.Millisecond):
		}
	}
}
