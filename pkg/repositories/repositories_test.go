package repositories_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"sitnis/pkg/repositories"
)

// fakeTx records whether the transaction was committed or rolled back.
// Only Commit and Rollback are used by InTx.
type fakeTx struct {
	pgx.Tx
	committed, rolledBack bool
}

func (t *fakeTx) Commit(context.Context) error {
	t.committed = true
	return nil
}

func (t *fakeTx) Rollback(context.Context) error {
	if t.committed || t.rolledBack {
		return pgx.ErrTxClosed
	}

	t.rolledBack = true

	return nil
}

type fakeDB struct {
	repositories.DBTX
	tx *fakeTx
}

func (d *fakeDB) Begin(context.Context) (pgx.Tx, error) {
	d.tx = &fakeTx{}
	return d.tx, nil
}

func TestInTxCommits(t *testing.T) {
	db := &fakeDB{}
	if err := repositories.InTx(t.Context(), db, func(pgx.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}

	if !db.tx.committed || db.tx.rolledBack {
		t.Fatalf("committed=%v rolledBack=%v", db.tx.committed, db.tx.rolledBack)
	}
}

func TestInTxRollsBackOnError(t *testing.T) {
	db := &fakeDB{}
	errBoom := errors.New("boom")

	err := repositories.InTx(t.Context(), db, func(pgx.Tx) error { return errBoom })
	if !errors.Is(err, errBoom) {
		t.Fatalf("error %v, want boom", err)
	}

	if db.tx.committed || !db.tx.rolledBack {
		t.Fatalf("committed=%v rolledBack=%v", db.tx.committed, db.tx.rolledBack)
	}
}

func TestInTxRollsBackOnPanic(t *testing.T) {
	db := &fakeDB{}

	defer func() {
		if recover() == nil {
			t.Fatal("panic was swallowed")
		}

		if db.tx.committed || !db.tx.rolledBack {
			t.Fatalf("committed=%v rolledBack=%v", db.tx.committed, db.tx.rolledBack)
		}
	}()

	_ = repositories.InTx(t.Context(), db, func(pgx.Tx) error { panic("boom") })
}
