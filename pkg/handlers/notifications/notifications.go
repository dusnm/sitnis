// Package notifications implements the inbox, monthly report and Web
// Push endpoints.
package notifications

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/dusnm/sienna"
	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/dto"
	dtonotes "sitnis/pkg/dto/notifications"
	"sitnis/pkg/handlers/handlererrors"
	"sitnis/pkg/identity"
	"sitnis/pkg/models"
)

// Inbox is what the inbox and push handlers need;
// *services/notifications.Service implements it.
type Inbox interface {
	List(ctx context.Context, userID pgtype.UUID) ([]models.Notification, error)
	Unread(ctx context.Context, userID pgtype.UUID) (int, error)
	MarkRead(ctx context.Context, userID, id pgtype.UUID) error
	MarkAllRead(ctx context.Context, userID pgtype.UUID) error
	Dismiss(ctx context.Context, userID, id pgtype.UUID) error
	PublicKey() (string, error)
	Subscribe(ctx context.Context, sub models.PushSubscription) error
	Unsubscribe(ctx context.Context, userID, sessionID pgtype.UUID) error
	Subscribed(ctx context.Context, userID, sessionID pgtype.UUID) (bool, error)
}

// Reports serves monthly reports; *services/monthlyreports.Service
// implements it.
type Reports interface {
	List(ctx context.Context, userID pgtype.UUID, limit, offset int) ([]models.MonthlyReport, int, error)
	Open(ctx context.Context, userID, id pgtype.UUID) (models.MonthlyReport, io.ReadCloser, error)
}

func user(r *http.Request) (identity.User, error) {
	u, ok := identity.CurrentUser(r.Context())
	if !ok || !u.ID.Valid {
		return identity.User{}, sienna.Unauthorized("Sign in as a user to see your notifications.")
	}

	return u, nil
}

// List handles GET /api/v1/notifications.
//
//	@Summary		List your notifications
//	@Description	Your inbox, newest first (at most 50). A monthly_report entry says the report for its month is ready.
//	@Tags			notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=[]dtonotes.Notification}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/notifications [get]
func List(svc Inbox) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		list, err := svc.List(r.Context(), u.ID)
		if err != nil {
			return handlererrors.Map(err)
		}

		out := make([]dtonotes.Notification, len(list))
		for i, n := range list {
			out[i] = dtonotes.FromNotification(n)
		}

		return sienna.OK(w, out)
	}
}

// Unread handles GET /api/v1/notifications/unread.
//
//	@Summary		Count your unread notifications
//	@Tags			notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtonotes.Unread}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/notifications/unread [get]
func Unread(svc Inbox) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		n, err := svc.Unread(r.Context(), u.ID)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtonotes.Unread{Count: n})
	}
}

// MarkRead handles POST /api/v1/notifications/{id}/read.
//
//	@Summary		Mark a notification read
//	@Tags			notifications
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Notification ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such notification of yours"
//	@Router			/api/v1/notifications/{id}/read [post]
func MarkRead(svc Inbox) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The notification was not found.")
		}

		if err := svc.MarkRead(r.Context(), u.ID, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// Dismiss handles DELETE /api/v1/notifications/{id}.
//
//	@Summary		Dismiss a notification
//	@Description	Removes it from your inbox. A monthly report it announced stays in /api/v1/monthly-reports.
//	@Tags			notifications
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Notification ID"	format(uuid)
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such notification of yours"
//	@Router			/api/v1/notifications/{id} [delete]
func Dismiss(svc Inbox) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The notification was not found.")
		}

		if err := svc.Dismiss(r.Context(), u.ID, id); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// MarkAllRead handles POST /api/v1/notifications/read.
//
//	@Summary		Mark all your notifications read
//	@Tags			notifications
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/notifications/read [post]
func MarkAllRead(svc Inbox) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		if err := svc.MarkAllRead(r.Context(), u.ID); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// ListReports handles GET /api/v1/monthly-reports.
//
//	@Summary		List your monthly reports
//	@Description	The PDF reports made for you on the 1st of each month, newest month first, a page at a time.
//	@Tags			notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Param			limit	query		int	false	"Page size"			minimum(1)	maximum(100)	default(10)
//	@Param			offset	query		int	false	"Reports to skip"	minimum(0)	default(0)
//	@Success		200		{object}	apidoc.PaginatedEnvelope{data=[]dtonotes.MonthlyReport}
//	@Failure		400		{object}	apidoc.Problem	"Invalid limit or offset"
//	@Failure		401		{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/monthly-reports [get]
func ListReports(svc Reports) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		page, err := sienna.ParsePage(r, dtonotes.DefaultReportLimit, dtonotes.MaxReportLimit)
		if err != nil {
			return err
		}

		list, total, err := svc.List(r.Context(), u.ID, page.Limit, page.Offset)
		if err != nil {
			return handlererrors.Map(err)
		}

		out := make([]dtonotes.MonthlyReport, len(list))
		for i, m := range list {
			out[i] = dtonotes.FromReport(m)
		}

		page.Total = total

		return sienna.Paginated(w, r, out, page)
	}
}

// ReportPDF handles GET /api/v1/monthly-reports/{id}/pdf.
//
//	@Summary		Download a monthly report
//	@Description	The report as a PDF (an attachment named sitnis-YYYY-MM.pdf).
//	@Tags			notifications
//	@Produce		application/pdf
//	@Security		BearerAuth
//	@Param			id	path	string	true	"Report ID"	format(uuid)
//	@Success		200
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		404	{object}	apidoc.Problem	"No such report of yours"
//	@Router			/api/v1/monthly-reports/{id}/pdf [get]
func ReportPDF(svc Reports) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		id, err := dto.ParseID(r.PathValue("id"))
		if err != nil || !id.Valid {
			return sienna.NotFound("The report was not found.")
		}

		m, body, err := svc.Open(r.Context(), u.ID, id)
		if err != nil {
			return handlererrors.Map(err)
		}
		defer func() { _ = body.Close() }()

		h := w.Header()
		h.Set("Content-Type", "application/pdf")
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="sitnis-%s.pdf"`, m.Month.Format("2006-01")))
		h.Set("Content-Length", strconv.FormatInt(m.Size, 10))
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = io.Copy(w, body)
		}

		return nil
	}
}

// Push handles GET /api/v1/push.
//
//	@Summary		Push notification status
//	@Description	Whether the server sends push notifications, the VAPID key to subscribe with, and whether this session's browser is subscribed.
//	@Tags			notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	apidoc.Envelope{data=dtonotes.Push}
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/push [get]
func Push(svc Inbox) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		key, err := svc.PublicKey()
		if err != nil {
			return sienna.OK(w, dtonotes.Push{})
		}

		subscribed, err := svc.Subscribed(r.Context(), u.ID, u.SessionID)
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.OK(w, dtonotes.Push{Enabled: true, PublicKey: key, Subscribed: subscribed})
	}
}

// Subscribe handles PUT /api/v1/push/subscription.
//
//	@Summary		Turn on push notifications in this browser
//	@Description	Send the browser's PushSubscription (its toJSON()). It lasts as long as this session: signing out of this device turns it off.
//	@Tags			notifications
//	@Accept			json
//	@Security		BearerAuth
//	@Param			body	body	dtonotes.SubscriptionRequest	true	"The subscription"
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Failure		409	{object}	apidoc.Problem	"Push is not set up on this server (code push_disabled)"
//	@Failure		422	{object}	apidoc.Problem	"Not a valid subscription of a known push service (code invalid_subscription)"
//	@Router			/api/v1/push/subscription [put]
func Subscribe(svc Inbox) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		in, err := sienna.DecodeJSON[dtonotes.SubscriptionRequest](r, 8<<10)
		if err != nil {
			return err
		}

		err = svc.Subscribe(r.Context(), models.PushSubscription{
			UserID: u.ID, SessionID: u.SessionID, Endpoint: in.Endpoint, P256DH: in.Keys.P256DH, Auth: in.Keys.Auth,
		})
		if err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}

// Unsubscribe handles DELETE /api/v1/push/subscription.
//
//	@Summary		Turn off push notifications in this browser
//	@Tags			notifications
//	@Security		BearerAuth
//	@Success		204
//	@Failure		401	{object}	apidoc.Problem	"Not signed in"
//	@Router			/api/v1/push/subscription [delete]
func Unsubscribe(svc Inbox) sienna.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		u, err := user(r)
		if err != nil {
			return err
		}

		if err := svc.Unsubscribe(r.Context(), u.ID, u.SessionID); err != nil {
			return handlererrors.Map(err)
		}

		return sienna.NoContent(w)
	}
}
