package auth

import (
	"net/http"

	"github.com/dusnm/sienna"

	"sitnis/pkg/dto"
	dtoauth "sitnis/pkg/dto/auth"
	"sitnis/pkg/handlers/handlererrors"
)

// DeleteAccount handles POST /api/v1/me/delete: deletes the signed-in
// user's account for good, with their sessions.
//
//	@Summary		Delete the account
//	@Description	Deletes the account and the user's personal data for good; every session ends. Needs the password, a current code when two-factor is on, and confirm set to the phrase "obriši moj nalog" (spaces around it and case don't matter). The user's expenses go to give_to, another member of their household, or are deleted without it; expenses they entered for others stay with them. A household they are the last member of is deleted. While a copy of their data is being prepared the account can't be deleted (export_pending). A confirmation is mailed while the server sends email.
//	@Tags			auth
//	@Accept			json
//	@Security		BearerAuth
//	@Param			body	body	dtoauth.DeleteAccountRequest	true	"Password, code, confirmation and who takes the expenses over"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in, or wrong password (invalid_credentials)"
//	@Failure		409	{object}	apidoc.Problem	"A data export is being prepared (export_pending)"
//	@Failure		422	{object}	apidoc.Problem	"Wrong or missing phrase (confirmation_required), give_to not another household member (owner_not_member), a missing (totp_required) or wrong (invalid_totp_code) code, or an invalid request"
//	@Failure		429	{object}	apidoc.Problem	"Too many requests from this IP (code rate_limited)"
//	@Router			/api/v1/me/delete [post]
func DeleteAccount(svc Service) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := currentUser(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtoauth.DeleteAccountRequest](r, maxBody)
		if err != nil {
			return err
		}

		giveTo, err := dto.ParseID(in.GiveTo)
		if err != nil {
			var bad sienna.ValidationError
			bad.Add("/give_to", "must be a UUID")

			return bad.Err()
		}

		if err := svc.DeleteAccount(r.Context(), u.Principal(), in.Password, in.Code, in.Confirm, giveTo); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
