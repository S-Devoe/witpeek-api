package db

import (
	"context"
	"log"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

var testStore Store

const (
	testDBSource = "postgresql://deevoe:deevoe1234@localhost:5432/witpeek?sslmode=disable"
)

func TestMain(m *testing.M) {

	var err error

	connPool, err := pgxpool.New(context.Background(), testDBSource)
	if err != nil {
		log.Fatal("cannot connect to db: ", err)
	}
	testStore = NewStore(connPool)

	m.Run()
}
