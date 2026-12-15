package users

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/repositories"
)

var (
	// ErrExportPending means a copy of the user's data is still being
	// compiled, so the account can't be deleted yet.
	ErrExportPending = errors.New("data export pending")

	// ErrNotMember means the member to give the expenses to is not
	// another member of the user's household.
	ErrNotMember = errors.New("not another member of the household")
)

// DeletedAccount is what Delete removed: enough to tell the user and to
// delete their files.
type DeletedAccount struct {
	Email       string
	DisplayName string
	// GivenTo is the display name of the member who took the expenses
	// over; empty when they were deleted.
	GivenTo string
	// Files are the storage keys of the user's files (profile photo,
	// monthly reports, data exports), to delete after the commit.
	Files []string
}

// Delete deletes the user's account in one transaction. With a valid
// giveTo, which must be another member of the user's household
// (ErrNotMember otherwise), the user's expenses and subscriptions become
// giveTo's, items included; a receipt giveTo already has is deleted rather than
// duplicated. Without one they are deleted. A household the user is the
// last member of is deleted with its categories and invites. Expenses the
// user entered for others stay theirs (added_by becomes NULL). While a
// data export is pending it returns ErrExportPending and deletes nothing;
// an unknown user is repositories.ErrNotFound.
func (r *Repository) Delete(ctx context.Context, userID, giveTo pgtype.UUID) (DeletedAccount, error) {
	var d DeletedAccount

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		d = DeletedAccount{}

		// Locking the user row keeps a new export (its foreign key needs a
		// share lock) from starting until the transaction ends.
		var photo pgtype.Text
		if err := tx.QueryRow(ctx, `
			SELECT email, display_name, photo_key FROM users WHERE id = $1 FOR UPDATE`,
			userID).Scan(&d.Email, &d.DisplayName, &photo); err != nil {
			return repositories.NotFound(err)
		}

		if photo.Valid {
			d.Files = append(d.Files, photo.String)
		}

		var household pgtype.UUID
		var members int
		if err := tx.QueryRow(ctx, `
			SELECT m.household_id,
				(SELECT count(*) FROM household_members o WHERE o.household_id = m.household_id)
			FROM household_members m WHERE m.user_id = $1
			FOR UPDATE`, userID).Scan(&household, &members); err != nil {
			return repositories.NotFound(err)
		}

		var pending pgtype.UUID
		err := tx.QueryRow(ctx, `
			SELECT id FROM data_exports WHERE user_id = $1 AND status = 'pending' FOR UPDATE`,
			userID).Scan(&pending)
		if err == nil {
			return ErrExportPending
		}

		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		last := members <= 1

		// The reports deleted with the user, and with their household when
		// they are its last member: former members' reports of it go too.
		rows, err := tx.Query(ctx, `
			SELECT storage_key FROM monthly_reports WHERE user_id = $1 OR ($3 AND household_id = $2)
			UNION ALL
			SELECT storage_key FROM data_exports WHERE user_id = $1 AND storage_key IS NOT NULL`,
			userID, household, last)
		if err != nil {
			return err
		}

		keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}

		d.Files = append(d.Files, keys...)

		if giveTo.Valid {
			if err := handOver(ctx, tx, userID, giveTo, household, &d.GivenTo); err != nil {
				return err
			}
		}

		// Icons of the subscriptions deleted with the user: all of theirs
		// unless handed over, and the household's when it goes too.
		rows, err = tx.Query(ctx, `
			SELECT icon_key FROM subscriptions
			WHERE icon_key IS NOT NULL AND (owner_id = $1 OR ($2 AND household_id = $3))`, userID, last, household)
		if err != nil {
			return err
		}

		icons, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}

		d.Files = append(d.Files, icons...)

		if last {
			if _, err := tx.Exec(ctx, `DELETE FROM households WHERE id = $1`, household); err != nil {
				return err
			}
		}

		// Everything else of the user's cascades; who entered an expense,
		// acted in a notification or made or used an invite becomes NULL.
		// Their parts of split bills go back to the bills' owners.
		if _, err = tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
			return err
		}

		if last {
			return nil
		}

		return repositories.PruneSplits(ctx, tx, household)
	})

	return d, err
}

// handOver gives the user's expenses and subscriptions in household to
// giveTo, another member of it whose display name it stores in name.
// Items follow by ON UPDATE CASCADE. A receipt giveTo already has (expenses are unique per
// owner and invoice number, and joining a household can bring the same
// receipt twice) is deleted instead.
func handOver(ctx context.Context, tx pgx.Tx, userID, giveTo, household pgtype.UUID, name *string) error {
	if giveTo == userID {
		return ErrNotMember
	}

	// The share lock keeps giveTo in the household until the commit.
	err := tx.QueryRow(ctx, `
		SELECT u.display_name FROM household_members m JOIN users u ON u.id = m.user_id
		WHERE m.user_id = $1 AND m.household_id = $2
		FOR SHARE OF m`, giveTo, household).Scan(name)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotMember
	}

	if err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		DELETE FROM expenses e
		WHERE e.owner_id = $1 AND e.household_id = $3 AND e.invoice_number IS NOT NULL
		  AND EXISTS (SELECT 1 FROM expenses o WHERE o.owner_id = $2 AND o.invoice_number = e.invoice_number)`,
		userID, giveTo, household); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `UPDATE expenses SET owner_id = $2 WHERE owner_id = $1 AND household_id = $3`, userID, giveTo, household); err != nil {
		return err
	}

	// Subscriptions too: the household keeps paying for them.
	_, err = tx.Exec(ctx, `UPDATE subscriptions SET owner_id = $2 WHERE owner_id = $1 AND household_id = $3`, userID, giveTo, household)

	return err
}
