// Package households stores households, their members and invites, and
// moves a member's expenses between households.
//
// Every user is in exactly one household: a personal one of their own
// until they join another. A user's expenses always belong to their
// current household, so joining brings them in and leaving takes them
// out; their items' categories are remapped to the new household's.
package households

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/models"
	"sitnis/pkg/repositories"
	"sitnis/pkg/repositories/categories"
	"sitnis/pkg/taxonomy"
)

var (
	// ErrInviteNotFound means the code is unknown, used or expired.
	ErrInviteNotFound = errors.New("invite not found")
	// ErrAlreadyMember means the user is already in that household.
	ErrAlreadyMember = errors.New("already a member of the household")
	// ErrLastMember means the user is the household's only member, so
	// they can't leave it.
	ErrLastMember = errors.New("the only member can't leave the household")
	// ErrNotMember means the user isn't in the household.
	ErrNotMember = errors.New("not a member of the household")
)

// maxName caps a household's name, in characters.
const maxName = 100

// Repository reads and writes households, household_members and
// household_invites.
type Repository struct {
	db repositories.DBTX
	// now is the clock; tests replace it.
	now func() time.Time
}

// New creates a repository.
func New(db repositories.DBTX) *Repository {
	return &Repository{db: db, now: time.Now}
}

// PersonalName is the name of a user's personal household.
func PersonalName(displayName string) string {
	name := "Domaćinstvo " + displayName
	for utf8.RuneCountInString(name) > maxName {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}

	return name
}

// CreatePersonal creates a personal household for the user, with the
// default categories, and makes them its member. It runs on tx, which the
// caller commits (registration creates the user in the same one). The
// user must not be in a household yet.
func CreatePersonal(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, displayName string) (pgtype.UUID, error) {
	id := models.NewID()
	if _, err := tx.Exec(ctx, `INSERT INTO households (id, name) VALUES ($1, $2)`, id, PersonalName(displayName)); err != nil {
		return pgtype.UUID{}, err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO household_members (user_id, household_id) VALUES ($1, $2)`, userID, id); err != nil {
		return pgtype.UUID{}, err
	}

	return id, categories.New(tx).InsertDefaults(ctx, id)
}

// Membership returns a user's household and whether the user is an
// administrator (users.is_admin), in one query: request authentication
// needs both. repositories.ErrNotFound when the user has no household.
func (r *Repository) Membership(ctx context.Context, userID pgtype.UUID) (pgtype.UUID, bool, error) {
	var id pgtype.UUID
	var admin bool
	err := r.db.QueryRow(ctx, `
		SELECT m.household_id, u.is_admin
		FROM household_members m JOIN users u ON u.id = m.user_id
		WHERE m.user_id = $1`, userID).Scan(&id, &admin)

	return id, admin, repositories.NotFound(err)
}

// Get returns a household with its members, earliest first.
func (r *Repository) Get(ctx context.Context, id pgtype.UUID) (models.Household, error) {
	h := models.Household{ID: id}
	if err := r.db.QueryRow(ctx, `SELECT name, created_at FROM households WHERE id = $1`, id).Scan(&h.Name, &h.CreatedAt); err != nil {
		return models.Household{}, repositories.NotFound(err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT m.user_id, u.display_name, m.joined_at, COALESCE(u.photo_key, '')
		FROM household_members m JOIN users u ON u.id = m.user_id
		WHERE m.household_id = $1
		ORDER BY m.joined_at, m.user_id`, id)
	if err != nil {
		return models.Household{}, err
	}

	h.Members, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.Member, error) {
		var m models.Member
		err := row.Scan(&m.UserID, &m.DisplayName, &m.JoinedAt, &m.PhotoKey)

		return m, err
	})

	return h, err
}

// Rename sets a household's name.
func (r *Repository) Rename(ctx context.Context, id pgtype.UUID, name string) error {
	tag, err := r.db.Exec(ctx, `UPDATE households SET name = $2 WHERE id = $1`, id, name)
	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return repositories.ErrNotFound
	}

	return nil
}

// CreateInvite stores a new invite code (its hash) for the household.
func (r *Repository) CreateInvite(ctx context.Context, householdID, createdBy pgtype.UUID, codeHash []byte, expiresAt time.Time) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO household_invites (code_hash, household_id, created_by, expires_at) VALUES ($1, $2, $3, $4)`,
		codeHash, householdID, createdBy, expiresAt)

	return err
}

// Join uses an invite: the user moves into its household with their
// expenses. Errors are ErrInviteNotFound (unknown, used or expired) and
// ErrAlreadyMember (the invite is for their own household; it stays
// unused).
func (r *Repository) Join(ctx context.Context, userID pgtype.UUID, codeHash []byte) (pgtype.UUID, error) {
	var target pgtype.UUID

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		now := r.now()
		err := tx.QueryRow(ctx, `
			SELECT household_id FROM household_invites
			WHERE code_hash = $1 AND used_at IS NULL AND expires_at > $2
			FOR UPDATE`, codeHash, now).Scan(&target)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteNotFound
		}

		if err != nil {
			return err
		}

		from, err := householdOf(ctx, tx, userID)
		if err != nil {
			return err
		}

		if from == target {
			return ErrAlreadyMember
		}

		if _, err := tx.Exec(ctx, `UPDATE household_invites SET used_by = $2, used_at = $3 WHERE code_hash = $1`, codeHash, userID, now); err != nil {
			return err
		}

		return move(ctx, tx, userID, from, target)
	})

	return target, err
}

// Leave moves the user out of their household into a new personal one,
// with their expenses. ErrLastMember when they are its only member.
func (r *Repository) Leave(ctx context.Context, userID pgtype.UUID) (pgtype.UUID, error) {
	return r.split(ctx, userID, pgtype.UUID{})
}

// Remove moves another member out of the household into a new personal
// household, with their expenses. ErrNotMember when they aren't in it.
func (r *Repository) Remove(ctx context.Context, householdID, memberID pgtype.UUID) (pgtype.UUID, error) {
	return r.split(ctx, memberID, householdID)
}

// split gives the user a new personal household and moves them there.
// With a valid expect, the user must be in that household.
func (r *Repository) split(ctx context.Context, userID, expect pgtype.UUID) (pgtype.UUID, error) {
	var personal pgtype.UUID

	err := repositories.InTx(ctx, r.db, func(tx pgx.Tx) error {
		var from pgtype.UUID
		var displayName string
		var members int
		err := tx.QueryRow(ctx, `
			SELECT m.household_id, u.display_name,
				(SELECT count(*) FROM household_members o WHERE o.household_id = m.household_id)
			FROM household_members m JOIN users u ON u.id = m.user_id
			WHERE m.user_id = $1
			FOR UPDATE OF m`, userID).Scan(&from, &displayName, &members)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && expect.Valid && from != expect) {
			return ErrNotMember
		}

		if err != nil {
			return err
		}

		if members <= 1 {
			return ErrLastMember
		}

		// The new household exists before the user moves in.
		personal = models.NewID()
		if _, err := tx.Exec(ctx, `INSERT INTO households (id, name) VALUES ($1, $2)`, personal, PersonalName(displayName)); err != nil {
			return err
		}

		if err := categories.New(tx).InsertDefaults(ctx, personal); err != nil {
			return err
		}

		return move(ctx, tx, userID, from, personal)
	})

	return personal, err
}

func householdOf(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (pgtype.UUID, error) {
	var id pgtype.UUID
	err := tx.QueryRow(ctx, `SELECT household_id FROM household_members WHERE user_id = $1 FOR UPDATE`, userID).Scan(&id)

	return id, repositories.NotFound(err)
}

// move puts the user in household to, with their expenses (their items
// follow by ON UPDATE CASCADE; a receipt without items gets to's group of
// the same code or name, else Ostalo), and remaps those items' categories
// to to's: by code for coded ones, else by name, copying any to lacks. The
// household left behind is deleted when it has no members. The items'
// category foreign key is deferred, so it holds again by commit.
func move(ctx context.Context, tx pgx.Tx, userID, from, to pgtype.UUID) error {
	if _, err := tx.Exec(ctx, `UPDATE household_members SET household_id = $2, joined_at = now() WHERE user_id = $1`, userID, to); err != nil {
		return err
	}

	// The categories the user's items use, and their counterparts in to.
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT c.id, c.name, COALESCE(c.code, 0), g.name, COALESCE(g.code, 0)
		FROM expense_items i
		JOIN categories c ON c.id = i.category_id AND c.household_id = i.household_id
		JOIN category_groups g ON g.id = c.group_id
		WHERE i.owner_id = $1 AND i.household_id = $2`, userID, from)
	if err != nil {
		return err
	}

	type category struct {
		id        pgtype.UUID
		name      string
		code      int16
		groupName string
		groupCode int16
	}

	used, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (category, error) {
		var c category
		err := row.Scan(&c.id, &c.name, &c.code, &c.groupName, &c.groupCode)

		return c, err
	})
	if err != nil {
		return err
	}

	var olds, news []pgtype.UUID
	for _, c := range used {
		var target pgtype.UUID
		err := tx.QueryRow(ctx, `
			SELECT id FROM categories
			WHERE household_id = $1 AND (($2 <> 0 AND code = $2) OR name = $3)
			ORDER BY ($2 <> 0 AND code = $2) IS TRUE DESC
			LIMIT 1`, to, c.code, c.name).Scan(&target)
		if errors.Is(err, pgx.ErrNoRows) {
			// A copy, in to's group with the same code, else the same name,
			// else Ostalo.
			target = models.NewID()
			_, err = tx.Exec(ctx, `
				INSERT INTO categories (id, household_id, name, code, group_id)
				VALUES ($1, $2, $3, NULLIF($4, 0), (
					SELECT id FROM category_groups
					WHERE household_id = $2 AND (($5 <> 0 AND code = $5) OR name = $6 OR code = $7)
					ORDER BY ($5 <> 0 AND code = $5) IS TRUE DESC, name = $6 DESC
					LIMIT 1))`,
				target, to, c.name, c.code, c.groupCode, c.groupName, taxonomy.Other)
		}

		if err != nil {
			return err
		}

		olds, news = append(olds, c.id), append(news, target)
	}

	// Bills are only split among members of their household: the user's
	// parts of bills that stay leave with them, and so do the others'
	// parts of the user's bills, which leave. A bill left with one member
	// isn't split any more.
	if _, err := tx.Exec(ctx, `
		DELETE FROM expense_splits s USING expenses e
		WHERE e.id = s.expense_id AND e.household_id = $2
		  AND ((s.user_id = $1) <> (e.owner_id = $1))`, userID, from); err != nil {
		return err
	}

	// And so do their lines of bills split by items: the owner's again.
	if _, err := tx.Exec(ctx, `
		DELETE FROM expense_item_splits s USING expenses e
		WHERE e.id = s.expense_id AND e.household_id = $2
		  AND ((s.user_id = $1) <> (e.owner_id = $1))`, userID, from); err != nil {
		return err
	}

	if err := repositories.PruneSplits(ctx, tx, from); err != nil {
		return err
	}

	// Bookmarks too stay within a household: the user's on bills that
	// stay, and the others' on the user's bills, which leave, go.
	if _, err := tx.Exec(ctx, `
		DELETE FROM expense_bookmarks b USING expenses e
		WHERE e.id = b.expense_id AND e.household_id = $2
		  AND ((b.user_id = $1) <> (e.owner_id = $1))`, userID, from); err != nil {
		return err
	}

	// Receipts without items keep their group: to's with the same code,
	// else the same name, else Ostalo.
	if _, err := tx.Exec(ctx, `
		UPDATE expenses e SET household_id = $3, category_group_id = (
			SELECT t.id FROM category_groups g, category_groups t
			WHERE g.id = e.category_group_id AND t.household_id = $3
			  AND ((g.code IS NOT NULL AND t.code = g.code) OR t.name = g.name OR t.code = $4)
			ORDER BY (t.code = g.code) IS TRUE DESC, (t.name = g.name) DESC
			LIMIT 1)
		WHERE e.owner_id = $1 AND e.household_id = $2`, userID, from, to, taxonomy.Other); err != nil {
		return err
	}

	// Their subscriptions go with them, and charge into to from now on.
	if _, err := tx.Exec(ctx, `
		UPDATE subscriptions SET household_id = $3 WHERE owner_id = $1 AND household_id = $2`, userID, from, to); err != nil {
		return err
	}

	if len(olds) > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE expense_items i SET category_id = m.new
			FROM unnest($3::uuid[], $4::uuid[]) AS m (old, new)
			WHERE i.owner_id = $1 AND i.household_id = $2 AND i.category_id = m.old`,
			userID, to, olds, news); err != nil {
			return err
		}
	}

	_, err = tx.Exec(ctx, `
		DELETE FROM households h WHERE h.id = $1
		  AND NOT EXISTS (SELECT 1 FROM household_members m WHERE m.household_id = h.id)`, from)

	return err
}
