package container

import (
	"crypto/rand"
	"fmt"
	"time"

	"sitnis/pkg/config"
	"sitnis/pkg/identity"
	"sitnis/pkg/ratelimit"
	"sitnis/pkg/security/seal"
	"sitnis/pkg/security/tokens"
	authsvc "sitnis/pkg/services/auth"
)

type securityGetters struct {
	signer       lazy[*tokens.Signer]
	totpKeys     lazy[*seal.Box]
	authLimiter  lazy[*ratelimit.Limiter]
	sessionsAuth lazy[*identity.Sessions]
}

// key returns a configured key, or a random one when none is set. serve
// refuses to start without the configured keys (config.CheckServe), so
// random keys only reach commands that never use them, such as routes.
func key(configured []byte) []byte {
	if configured != nil {
		return configured
	}

	k := make([]byte, config.KeySize)
	_, _ = rand.Read(k)

	return k
}

// Signer issues and verifies session tokens.
func (c *Container) Signer() *tokens.Signer {
	return c.security.signer.get(func() *tokens.Signer {
		s, err := tokens.New(key(c.Config.SigningKey), authsvc.TokenLifetime, c.Config.PowerSyncAudience)
		if err != nil {
			panic(fmt.Sprintf("signing key: %v", err)) // config validates the length
		}

		return s
	})
}

// TOTPKeys seals TOTP secrets at rest.
func (c *Container) TOTPKeys() *seal.Box {
	return c.security.totpKeys.get(func() *seal.Box {
		b, err := seal.New(key(c.Config.TOTPKey))
		if err != nil {
			panic(fmt.Sprintf("TOTP key: %v", err)) // config validates the length
		}

		return b
	})
}

// AuthLimiter limits requests to the authentication endpoints per client
// IP: 20 a minute.
func (c *Container) AuthLimiter() *ratelimit.Limiter {
	return c.security.authLimiter.get(func() *ratelimit.Limiter {
		return ratelimit.New(20, time.Minute)
	})
}

// SessionAuthenticator authenticates requests by session token and finds
// the user's household.
func (c *Container) SessionAuthenticator() *identity.Sessions {
	return c.security.sessionsAuth.get(func() *identity.Sessions {
		return identity.NewSessions(c.AuthService(), c.HouseholdsRepository())
	})
}
