// Package luxtest is the test harness of a lux app: a fresh Firebird database per test and a
// browser-like HTTP client. It does not import lux, so lux's own tests use it too.
package luxtest

import (
	"database/sql"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	_ "github.com/nakagami/firebirdsql"
)

var dbSeq atomic.Int64

// DB creates an empty Firebird database for t and returns its URL: url's, with the file swapped
// for t_<n>.fdb in the same server directory. The driver can't drop a database, so each test
// process numbers its databases from 1 and creating one overwrites what an earlier run left
// there; two test processes on one directory at once would share them.
func DB(t *testing.T, dbURL string) string {
	t.Helper()
	if !strings.Contains(dbURL, "://") {
		dbURL = "firebird://" + dbURL
	}
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatalf("luxtest: parse %q: %v", dbURL, err)
	}
	u.Path = path.Join(path.Dir(u.Path), "t_"+strconv.FormatInt(dbSeq.Add(1), 10)+".fdb")
	out := u.String()
	db, err := sql.Open("firebirdsql_createdb", out)
	if err != nil {
		t.Fatalf("luxtest: %v", err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Fatalf("luxtest: create %s: %v (is bin/firebird running?)", u.Path, err)
	}
	return out
}
