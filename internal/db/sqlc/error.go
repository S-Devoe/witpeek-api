package db

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	ForeignKeyViolation = "23503"
	UniqueViolation     = "23505"
	TransactionFailed   = "25P02"
	DeadlockDetected    = "40P01"
	TooManyConnections  = "53300"
	CheckViolation      = "23514"
)

var (
	ErrRecordNotFound      = pgx.ErrNoRows
	ErrForeignKeyViolation = &pgconn.PgError{
		Code: ForeignKeyViolation,
	}
	ErrUniqueViolation = &pgconn.PgError{
		Code: UniqueViolation,
	}
	ErrTransactionFailed = &pgconn.PgError{
		Code: TransactionFailed,
	}
	ErrDeadlockDetected = &pgconn.PgError{
		Code: DeadlockDetected,
	}
	ErrTooManyConnections = &pgconn.PgError{
		Code: TooManyConnections,
	}
	ErrCheckViolation = &pgconn.PgError{
		Code: CheckViolation,
	}
)

func ErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
