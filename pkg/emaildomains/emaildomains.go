// Package emaildomains tells addresses at disposable-mail services
// (mailinator.com, guerrillamail.com, 10minutemail.com and thousands
// more) from real ones, using the community list
// github.com/disposable-email-domains/disposable-email-domains, vendored
// and embedded.
//
// # Bundled lists
//
//   - blocklist.conf is disposable_email_blocklist.conf at commit
//     dca9932d56b7a38a6337efe296c8838bf0562a87 (2026-12-07).
//   - allowlist.conf is allowlist.conf at commit
//     de9d20d740fb58c972e54f0a9fe1f2112a31ac00 (2026-04-12), the last one
//     that has it: upstream removed the allowlist in the next commit
//     (0bccfe34), so this copy is frozen. None of its domains is on the
//     current blocklist; it is kept as a guard against regressions.
//
// Both are released by their authors under CC0 1.0 (public domain
// dedication, see LICENSE.txt in the source repository). Refresh the
// blocklist with `task emaildomains:update` after moving the pinned
// commit in Taskfile.yml, and review the diff.
package emaildomains

import (
	_ "embed"
	"strings"
	"sync"

	"golang.org/x/net/idna"
)

//go:embed blocklist.conf
var blocklistConf string

//go:embed allowlist.conf
var allowlistConf string

// bundled holds the embedded lists, parsed on first use.
type bundled struct {
	blocked, allowed map[string]struct{}
}

// loadBundled parses the embedded lists once.
var loadBundled = sync.OnceValue(func() bundled {
	return bundled{
		blocked: parseList(blocklistConf),
		allowed: parseList(allowlistConf),
	}
})

// parseList reads a domain-per-line list, skipping blank lines and #
// comments, and lowercases each domain.
func parseList(conf string) map[string]struct{} {
	set := make(map[string]struct{})
	for line := range strings.Lines(conf) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		set[normalizeDomain(line)] = struct{}{}
	}
	return set
}

// Checker matches addresses against the bundled block list, plus the
// operator's extra blocked domains, minus the bundled and operator's
// allowed ones. A domain covers its subdomains.
type Checker struct {
	blocked, allowed map[string]struct{}
}

// New creates a checker with extra blocked and allowed domains
// (APP_EMAIL_BLOCKED_DOMAINS, APP_EMAIL_ALLOWED_DOMAINS; lowercase, no
// trailing dot). Allowed wins over blocked.
func New(blocked, allowed []string) *Checker {
	return &Checker{blocked: toSet(blocked), allowed: toSet(allowed)}
}

// toSet normalizes domains into a set, dropping empty ones.
func toSet(domains []string) map[string]struct{} {
	set := make(map[string]struct{}, len(domains))
	for _, d := range domains {
		if d = normalizeDomain(d); d != "" {
			set[d] = struct{}{}
		}
	}
	return set
}

// Disposable reports whether email's domain, or a parent of it, is a
// disposable-mail service. An address without '@' is not.
func (c *Checker) Disposable(email string) bool {
	at := strings.LastIndexByte(email, '@')
	if at < 0 {
		return false
	}
	domain := normalizeDomain(email[at+1:])
	if domain == "" {
		return false
	}
	candidates := withParents(domain)
	b := loadBundled()
	if anyIn(candidates, b.allowed, c.allowed) {
		return false
	}
	return anyIn(candidates, b.blocked, c.blocked)
}

// normalizeDomain trims spaces, lowercases, strips a trailing dot and
// converts an internationalized domain to its ASCII (punycode) form;
// a domain IDNA rejects is used as is.
func normalizeDomain(d string) string {
	d = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(d)), ".")
	if ascii, err := idna.Lookup.ToASCII(d); err == nil {
		d = ascii
	}
	return d
}

// withParents returns domain and each parent domain above it, stopping
// before the bare top-level domain: a.b.mailinator.com gives
// a.b.mailinator.com, b.mailinator.com, mailinator.com.
func withParents(domain string) []string {
	out := []string{domain}
	for {
		dot := strings.IndexByte(domain, '.')
		if dot < 0 || !strings.Contains(domain[dot+1:], ".") {
			return out
		}
		domain = domain[dot+1:]
		out = append(out, domain)
	}
}

// anyIn reports whether any candidate is in any of the sets.
func anyIn(candidates []string, sets ...map[string]struct{}) bool {
	for _, d := range candidates {
		for _, set := range sets {
			if _, ok := set[d]; ok {
				return true
			}
		}
	}
	return false
}
