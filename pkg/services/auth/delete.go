package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/mailer"
	"sitnis/pkg/models"
	"sitnis/pkg/repositories/users"
)

// AccountDeleter deletes an account and what belongs to it;
// *repositories/users.Repository implements it.
type AccountDeleter interface {
	// Delete deletes the user in one transaction, giving their expenses
	// to giveTo when it is valid (users.ErrNotMember when giveTo isn't
	// another member of their household), and returns what it removed.
	// users.ErrExportPending while a data export is being compiled.
	Delete(ctx context.Context, userID, giveTo pgtype.UUID) (users.DeletedAccount, error)
}

// DirectMailer sends a rendered message at once, outside the outbox;
// *services/email.Service implements it.
type DirectMailer interface {
	SendNow(ctx context.Context, to mailer.Address, r mailer.Rendered) error
}

// MailRenderer renders an email; *mailer.Renderer implements it.
type MailRenderer interface {
	Render(kind models.EmailKind, data mailer.Data) (mailer.Rendered, error)
}

// DeleteAccount deletes the user's account for good, once they typed
// DeletePhrase (ErrConfirmationRequired otherwise, checked first) and
// signed in again: the password, and a current code when two-factor is on
// (ErrTOTPRequired without one, ErrInvalidTOTPCode for a wrong one).
//
// With a valid giveTo, another member of their household
// (ErrGiveToNotMember otherwise), the user's expenses become theirs;
// without one they are deleted. While a data export is being compiled it
// returns ErrExportPending. After the commit the user's files are deleted
// and, while the server sends email, a confirmation is mailed right away;
// failures there are only logged.
func (s *Service) DeleteAccount(ctx context.Context, p Principal, password, code, confirm string, giveTo pgtype.UUID) error {
	if strings.ToLower(strings.TrimSpace(confirm)) != DeletePhrase {
		return ErrConfirmationRequired
	}

	if s.d.Deleter == nil {
		return errors.New("account deletion is not configured")
	}

	if err := s.verifyPassword(ctx, p.UserID, password); err != nil {
		return err
	}

	creds, err := s.d.Credentials.Get(ctx, p.UserID)
	if err != nil {
		return err
	}

	if creds.TOTPEnabled() {
		if strings.TrimSpace(code) == "" {
			return ErrTOTPRequired
		}

		ok, err := s.checkTOTP(ctx, creds, code)
		if err != nil {
			return err
		}

		if !ok {
			return ErrInvalidTOTPCode
		}
	}

	d, err := s.d.Deleter.Delete(ctx, p.UserID, giveTo)
	switch {
	case errors.Is(err, users.ErrExportPending):
		return ErrExportPending
	case errors.Is(err, users.ErrNotMember):
		return ErrGiveToNotMember
	case err != nil:
		return err
	}

	// The account is gone; what's left must not stop with the request.
	ctx = context.WithoutCancel(ctx)
	log := s.d.Logger.With("user", p.UserID.String())

	if s.d.Files != nil {
		for _, key := range d.Files {
			if err := s.d.Files.Delete(ctx, key); err != nil {
				log.WarnContext(ctx, "deleting a deleted account's file", "key", key, "error", err)
			}
		}
	}

	s.mailDeleted(ctx, d)
	log.InfoContext(ctx, "account deleted", "expenses_given", d.GivenTo != "")

	return nil
}

// mailDeleted sends the confirmation that the account was deleted. It
// can't be queued (the outbox's rows go with the account), so it is sent
// at once; failures are logged.
func (s *Service) mailDeleted(ctx context.Context, d users.DeletedAccount) {
	if s.d.Email == nil || !s.d.Email.Enabled() || s.d.Mail == nil || s.d.MailRenderer == nil {
		return
	}

	data := &mailer.AccountDeletedData{Email: d.Email, When: s.d.Now(), GivenTo: d.GivenTo}
	data.SiteURL = s.d.Email.Link("")

	r, err := s.d.MailRenderer.Render(models.EmailAccountDeleted, data)
	if err == nil {
		err = s.d.Mail.SendNow(ctx, mailer.Address{Address: d.Email, Name: d.DisplayName}, r)
	}

	if err != nil {
		s.d.Logger.WarnContext(ctx, "sending a mail", "kind", string(models.EmailAccountDeleted), "error", err)
	}
}
