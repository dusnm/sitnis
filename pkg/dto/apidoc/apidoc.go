// Package apidoc describes response shapes for the generated API
// documentation (Swagger). sienna writes these shapes itself; the types
// here only mirror them for swag, which cannot see sienna's custom JSON
// encoding. Keep them in step with sienna's Envelope and Problem.
package apidoc

// Envelope wraps every successful JSON API response: {"data": ...}. In
// annotations, compose it with the payload: apidoc.Envelope{data=Type}.
type Envelope struct {
	Data any `json:"data"`
} //	@name	Envelope

// PaginatedEnvelope wraps one page of a list: {"data": [...], "meta":
// {...}}, sent with a Link header (first, prev, next, last). Mirrors
// sienna.Paginated.
type PaginatedEnvelope struct {
	Data any  `json:"data"`
	Meta Meta `json:"meta"`
} //	@name	PaginatedEnvelope

// Meta describes a page: how many match in all, and the page's limit and
// offset. Mirrors sienna.Meta.
type Meta struct {
	Total  int `json:"total" example:"137"`
	Limit  int `json:"limit" example:"20"`
	Offset int `json:"offset" example:"0"`
} //	@name	PageMeta

// Problem is an RFC 9457 error response (application/problem+json).
type Problem struct {
	Type   string `json:"type" example:"about:blank"`
	Title  string `json:"title" example:"Unauthorized"`
	Status int    `json:"status" example:"401"`
	// Detail is a message for the user.
	Detail   string `json:"detail,omitempty" example:"Enter the code from your authenticator app."`
	Instance string `json:"instance,omitempty" example:"/api/v1/auth/login"`
	// Code is a stable machine-readable code, e.g. "totp_required",
	// "invalid_credentials", "invalid_token", "rate_limited",
	// "invalid_totp_code", "validation_error".
	Code      string       `json:"code,omitempty" example:"totp_required"`
	RequestID string       `json:"request_id,omitempty"`
	Errors    []FieldError `json:"errors,omitempty"`
} //	@name	Problem

// FieldError is a problem with one request field, identified by JSON
// pointer.
type FieldError struct {
	Pointer   string `json:"pointer,omitempty" example:"/password"`
	Parameter string `json:"parameter,omitempty"`
	Detail    string `json:"detail" example:"must be 8 to 1024 bytes"`
} //	@name	FieldError

// Health is the body of GET /healthz.
type Health struct {
	Status string `json:"status" example:"ok"`
} //	@name	Health

// JWKS is the JSON Web Key Set at /.well-known/jwks.json.
type JWKS struct {
	Keys []JWK `json:"keys"`
} //	@name	JWKS

// JWK is an Ed25519 public key.
type JWK struct {
	KeyType string `json:"kty" example:"OKP"`
	Curve   string `json:"crv" example:"Ed25519"`
	X       string `json:"x"`
	KeyID   string `json:"kid" example:"d976c2f8bc8632e1"`
	Alg     string `json:"alg" example:"EdDSA"`
	Use     string `json:"use" example:"sig"`
} //	@name	JWK
