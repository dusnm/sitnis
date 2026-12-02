package auth

import (
	"net/http"

	"github.com/dusnm/sienna"

	"sitnis/pkg/security/tokens"
)

// JWKS handles GET /.well-known/jwks.json: the public key PowerSync
// verifies session tokens with.
//
//	@Summary		Token signing keys
//	@Description	JSON Web Key Set (Ed25519) that PowerSync verifies session tokens with. Not wrapped in an envelope.
//	@Tags			auth
//	@Produce		json
//	@Success		200	{object}	apidoc.JWKS
//	@Router			/.well-known/jwks.json [get]
func JWKS(signer *tokens.Signer) sienna.HandlerFunc {
	set := signer.JWKS()

	return func(w http.ResponseWriter, _ *http.Request) error {
		w.Header().Set("Cache-Control", "public, max-age=300")

		return sienna.JSON(w, http.StatusOK, set)
	}
}
