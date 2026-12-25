// Package admin implements the admin page's endpoints
// (/api/v1/admin/...), open to administrators only (app.RequireAdmin).
package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dusnm/sienna"
	"github.com/dusnm/sienna/audit"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/backups"
	"sitnis/pkg/dto"
	dtoadmin "sitnis/pkg/dto/admin"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/logfile"
	adminrepo "sitnis/pkg/repositories/admin"
	adminsvc "sitnis/pkg/services/admin"
)

// Service is what the handlers need; *services/admin.Service implements
// it.
type Service interface {
	Overview(ctx context.Context) (adminsvc.Overview, error)
	Users(ctx context.Context, q string) ([]adminrepo.User, error)
	Households(ctx context.Context) ([]adminrepo.Household, error)
	Invites(ctx context.Context) ([]adminrepo.Invite, error)
	Mail(ctx context.Context, status adminrepo.MailStatus) ([]adminrepo.Mail, error)
	RetryMail(ctx context.Context, id pgtype.UUID) error
	RetryAllMail(ctx context.Context) (int64, error)
	PushServices(ctx context.Context) ([]adminrepo.PushService, error)
	SignOut(ctx context.Context, userID pgtype.UUID) (int64, error)
	Jobs(ctx context.Context) ([]adminsvc.Job, adminrepo.JobFacts, error)
	RunJob(name string) error
	Logs(q logfile.Query) (logfile.Page, error)
	Backups() (backups.Report, error)
	Audit(ctx context.Context, q adminsvc.AuditQuery) (adminsvc.AuditPage, error)
	Memory() adminsvc.Memory
}

// Handlers are the admin endpoints.
type Handlers struct {
	Svc Service
	// SessionLifetime is how long a session lasts from its last refresh,
	// to tell when a user was last active.
	SessionLifetime time.Duration
	// EmailOn and PushOn say whether the server sends mail and push.
	EmailOn, PushOn bool
}

// Overview handles GET /api/v1/admin/overview.
//
//	@Summary		Admin: overview
//	@Description	The server's release, schema, what it was configured to do, counts of accounts and stored data, mail and data export trouble, the cache and the jobs whose last run failed. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Overview}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/overview [get]
func (h Handlers) Overview() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		o, err := h.Svc.Overview(r.Context())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromOverview(o))
	}
}

// Users handles GET /api/v1/admin/users.
//
//	@Summary		Admin: accounts
//	@Description	Accounts, newest first (500 at most): email, name, whether the address is confirmed, two-factor, admin, household, sessions, last activity. Never a household's data. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Param			q	query		string	false	"Part of the email or display name"
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Users}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/users [get]
func (h Handlers) Users() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(q) > 200 {
			q = q[:200]
		}

		us, err := h.Svc.Users(r.Context(), q)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromUsers(us, h.SessionLifetime))
	}
}

// Households handles GET /api/v1/admin/households.
//
//	@Summary		Admin: households
//	@Description	Households, newest first: their members and how many expenses and subscriptions they hold, never which. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Households}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/households [get]
func (h Handlers) Households() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		hs, err := h.Svc.Households(r.Context())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromHouseholds(hs))
	}
}

// SignOut handles POST /api/v1/admin/users/{id}/sign-out.
//
//	@Summary		Admin: sign a user out everywhere
//	@Description	Ends all of the user's sessions (and so their push notifications), e.g. for a lost phone. Their data is untouched; they can sign in again. Administrators only; audited.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"User ID"	format(uuid)
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.SignedOut}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Failure		404	{object}	apidoc.Problem	"No such user"
//	@Router			/api/v1/admin/users/{id}/sign-out [post]
func (h Handlers) SignOut() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The user was not found.")
		}

		audit.Add(r.Context(), slog.String("user", id.String()))

		n, err := h.Svc.SignOut(r.Context(), id)
		if err != nil {
			return handlererrors.Map(err)
		}

		audit.Add(r.Context(), slog.Int64("sessions", n))

		return sienna.OK(w, dtoadmin.SignedOut{Sessions: n})
	}
}

// Invites handles GET /api/v1/admin/invites.
//
//	@Summary		Admin: registration invites
//	@Description	Every registration invite, newest first (500 at most): who made it (empty: the server), its state, who used it. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Invites}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/invites [get]
func (h Handlers) Invites() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		is, err := h.Svc.Invites(r.Context())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromInvites(is))
	}
}

// Mail handles GET /api/v1/admin/email.
//
//	@Summary		Admin: outgoing mail
//	@Description	Mail waiting to be sent (status=queued, the default) or given up on (status=failed), newest first (200 at most): kind, recipient, attempts, the last error. Never the subject, text or links. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Param			status	query		string	false	"queued or failed"	Enums(queued, failed)
//	@Success		200		{object}	apidoc.Envelope{data=dtoadmin.MailList}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		403		{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Failure		422		{object}	apidoc.Problem	"Unknown status"
//	@Router			/api/v1/admin/email [get]
func (h Handlers) Mail() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		status := adminrepo.MailStatus(r.URL.Query().Get("status"))
		switch status {
		case "":
			status = adminrepo.MailQueued
		case adminrepo.MailQueued, adminrepo.MailFailed:
		default:
			return sienna.Unprocessable("status must be queued or failed.")
		}

		ms, err := h.Svc.Mail(r.Context(), status)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromMail(ms, status == adminrepo.MailFailed, h.EmailOn))
	}
}

// RetryMail handles POST /api/v1/admin/email/{id}/retry.
//
//	@Summary		Admin: send a failed mail again
//	@Description	Queues a mail that was given up on again, with no attempts made. Refused when its one-time link no longer works. Administrators only; audited.
//	@Tags			admin
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Mail ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Failure		409	{object}	apidoc.Problem	"Not failed, gone, or its link expired (code not_retryable)"
//	@Router			/api/v1/admin/email/{id}/retry [post]
func (h Handlers) RetryMail() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The mail was not found.")
		}

		audit.Add(r.Context(), slog.String("mail", id.String()))
		if err := h.Svc.RetryMail(r.Context(), id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// RetryAllMail handles POST /api/v1/admin/email/retry.
//
//	@Summary		Admin: send all failed mail again
//	@Description	Queues every mail that was given up on and can be sent again (its link, if any, still works). Administrators only; audited.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Retried}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/email/retry [post]
func (h Handlers) RetryAllMail() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		n, err := h.Svc.RetryAllMail(r.Context())
		if err != nil {
			return handlererrors.Map(err)
		}

		audit.Add(r.Context(), slog.Int64("queued", n))

		return sienna.OK(w, dtoadmin.Retried{Queued: n})
	}
}

// Push handles GET /api/v1/admin/push.
//
//	@Summary		Admin: push subscriptions
//	@Description	How many devices get push notifications, by push service; never their addresses. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Push}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/push [get]
func (h Handlers) Push() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ps, err := h.Svc.PushServices(r.Context())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromPush(ps, h.PushOn))
	}
}

// Jobs handles GET /api/v1/admin/jobs.
//
//	@Summary		Admin: background jobs
//	@Description	Each background job: whether it's on, how its runs since the server started went, whether it can be started by hand, and what the database says (the latest exchange rates, price lists, monthly reports, pending exports, receipts and icons). Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Jobs}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/jobs [get]
func (h Handlers) Jobs() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		js, facts, err := h.Svc.Jobs(r.Context())
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromJobs(js, facts))
	}
}

// RunJob handles POST /api/v1/admin/jobs/{name}/run.
//
//	@Summary		Admin: run a job now
//	@Description	Starts the exchange rate or price list refresh now, in the background; GET /api/v1/admin/jobs shows how it went. Administrators only; audited.
//	@Tags			admin
//	@Security		BearerAuth
//	@Param			name	path	string	true	"The job"	Enums(rates, prices)
//	@Success		202
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Failure		404	{object}	apidoc.Problem	"No such job"
//	@Failure		409	{object}	apidoc.Problem	"It's running (code job_running), or can't be started by hand (code job_not_runnable)"
//	@Router			/api/v1/admin/jobs/{name}/run [post]
func (h Handlers) RunJob() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		name := r.PathValue("name")
		audit.Add(r.Context(), slog.String("job", name))

		if err := h.Svc.RunJob(name); err != nil {
			return handlererrors.Map(err)
		}

		w.WriteHeader(http.StatusAccepted)

		return nil
	}
}

// Logs handles GET /api/v1/admin/logs.
//
//	@Summary		Admin: the application log
//	@Description	Records of the server's log file (APP_LOG_DIR), newest first, at least level (default WARN), containing q, without the request log unless requests=true; before= pages to older ones. Fields that look secret are blanked. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Param			level		query		string	false	"Least level"	Enums(DEBUG, INFO, WARN, ERROR)
//	@Param			q			query		string	false	"Text the record contains"
//	@Param			requests	query		bool	false	"Include the request log"
//	@Param			before		query		string	false	"Only records before this time (the previous page's before)"	format(date-time)
//	@Param			limit		query		int		false	"Records per page, 1-200 (default 100)"
//	@Success		200			{object}	apidoc.Envelope{data=dtoadmin.Logs}
//	@Failure		401			{object}	apidoc.Problem	"Not signed in"
//	@Failure		403			{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Failure		422			{object}	apidoc.Problem	"A parameter isn't valid"
//	@Router			/api/v1/admin/logs [get]
func (h Handlers) Logs() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		v := r.URL.Query()
		q := logfile.Query{Level: slog.LevelWarn, Text: strings.TrimSpace(v.Get("q")), Limit: 100}

		if s := v.Get("level"); s != "" {
			if err := q.Level.UnmarshalText([]byte(s)); err != nil {
				return sienna.Unprocessable("level must be DEBUG, INFO, WARN or ERROR.")
			}
		}

		if s := v.Get("requests"); s != "" {
			b, err := strconv.ParseBool(s)
			if err != nil {
				return sienna.Unprocessable("requests must be true or false.")
			}
			q.Requests = b
		}

		if s := v.Get("before"); s != "" {
			t, err := time.Parse(time.RFC3339Nano, s)
			if err != nil {
				return sienna.Unprocessable("before must be a date-time (RFC 3339).")
			}
			q.Before = t
		}

		if s := v.Get("limit"); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > logfile.MaxLimit {
				return sienna.Unprocessable("limit must be 1 to 200.")
			}
			q.Limit = n
		}

		if len(q.Text) > 200 {
			q.Text = q.Text[:200]
		}

		p, err := h.Svc.Logs(q)
		if errors.Is(err, adminsvc.ErrNoLog) {
			return sienna.OK(w, dtoadmin.Logs{Records: []dtoadmin.LogRecord{}})
		}

		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromLogs(p))
	}
}

// Backups handles GET /api/v1/admin/backups.
//
//	@Summary		Admin: backups
//	@Description	The server's borg backups of the database and stored files, as sitnisctl last reported them (APP_BACKUP_REPORT): for the local and the offsite repository, how the last run went, its archives, newest first, the newest one's sizes and the repository's. Names, times and sizes only; available is false when there is no report. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Backups}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/backups [get]
func (h Handlers) Backups() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		rep, err := h.Svc.Backups()
		if errors.Is(err, adminsvc.ErrNoBackups) {
			return sienna.OK(w, dtoadmin.Backups{Repositories: []dtoadmin.BackupRepository{}})
		}

		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromBackups(rep))
	}
}

// Audit handles GET /api/v1/admin/audit.
//
//	@Summary		Admin: the audit log
//	@Description	Events of the server's audit log file (in APP_LOG_DIR), newest first: sign-ins and refusals, exports, and every administrator request. Filter by outcome, by action (a name or its start: admin matches admin.users), by user (events by or about them) or by text; before= pages to older ones. The users an event mentions are named. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Param			outcome	query		string	false	"Outcome"	Enums(success, denied, failure)
//	@Param			action	query		string	false	"Action, or the start of one (e.g. admin or auth)"
//	@Param			actor	query		string	false	"A user's ID: events by them or about them (signed in, signed out by an administrator)"	format(uuid)
//	@Param			tokens	query		bool	false	"Include refused tokens (auth.invalid_credentials, auth.unauthenticated), which an app's expired token makes most of the log"
//	@Param			q		query		string	false	"Text the event contains"
//	@Param			before	query		string	false	"Only events before this time (the previous page's before)"	format(date-time)
//	@Param			limit	query		int		false	"Events per page, 1-200 (default 100)"
//	@Success		200		{object}	apidoc.Envelope{data=dtoadmin.Audit}
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Failure		403		{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Failure		422		{object}	apidoc.Problem	"A parameter isn't valid"
//	@Router			/api/v1/admin/audit [get]
func (h Handlers) Audit() sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		v := r.URL.Query()
		q := adminsvc.AuditQuery{
			Outcome: v.Get("outcome"), Action: strings.TrimSpace(v.Get("action")),
			Text: strings.TrimSpace(v.Get("q")), Limit: 100,
		}

		if s := v.Get("tokens"); s != "" {
			b, err := strconv.ParseBool(s)
			if err != nil {
				return sienna.Unprocessable("tokens must be true or false.")
			}
			q.Tokens = b
		}

		switch q.Outcome {
		case "", "success", "denied", "failure":
		default:
			return sienna.Unprocessable("outcome must be success, denied or failure.")
		}

		if s := v.Get("actor"); s != "" {
			if err := q.Actor.Scan(s); err != nil {
				return sienna.Unprocessable("actor must be a user's ID.")
			}
		}

		if s := v.Get("before"); s != "" {
			t, err := time.Parse(time.RFC3339Nano, s)
			if err != nil {
				return sienna.Unprocessable("before must be a date-time (RFC 3339).")
			}
			q.Before = t
		}

		if s := v.Get("limit"); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > logfile.MaxLimit {
				return sienna.Unprocessable("limit must be 1 to 200.")
			}
			q.Limit = n
		}

		if len(q.Text) > 200 {
			q.Text = q.Text[:200]
		}

		if len(q.Action) > 100 {
			q.Action = q.Action[:100]
		}

		p, err := h.Svc.Audit(r.Context(), q)
		if errors.Is(err, adminsvc.ErrNoAudit) {
			return sienna.OK(w, dtoadmin.Audit{Events: []dtoadmin.AuditEvent{}})
		}

		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtoadmin.FromAudit(p))
	}
}

// Memory handles GET /api/v1/admin/memory.
//
//	@Summary		Admin: memory
//	@Description	What the server's process uses now: its resident memory, what the Go runtime holds and its heap, the container's limit, goroutines and garbage collections. Cheap to read (it doesn't stop the program), so the admin page polls it every few seconds; for the same reason it isn't audited. Administrators only.
//	@Tags			admin
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtoadmin.Memory}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		403	{object}	apidoc.Problem	"Not an administrator (code admin_only)"
//	@Router			/api/v1/admin/memory [get]
func (h Handlers) Memory() sienna.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) error {
		return sienna.OK(w, dtoadmin.FromMemory(h.Svc.Memory()))
	}
}
