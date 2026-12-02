package store

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// BadText reports whether err is Postgres refusing text it cannot hold: a NUL byte, or bytes that are not UTF-8.
func BadText(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "22021"
}
