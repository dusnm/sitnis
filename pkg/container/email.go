package container

import (
	"context"
	"log/slog"

	"github.com/dusnm/sienna"

	"sitnis/pkg/emaildomains"
	"sitnis/pkg/handlers/unsubscribe"
	"sitnis/pkg/jobs"
	"sitnis/pkg/mailer"
	authrepo "sitnis/pkg/repositories/auth"
	emailrepo "sitnis/pkg/repositories/email"
	"sitnis/pkg/services/auth"
	"sitnis/pkg/services/email"
)

// emailGetters are the email services, built on first use.
type emailGetters struct {
	renderer lazy[*mailer.Renderer]
	service  lazy[*email.Service]
	worker   lazy[*email.Worker]
	domains  lazy[*emaildomains.Checker]
}

// MailRenderer renders the emails and the unsubscribe pages (templates
// read from disk in development). A broken template stops the app here.
func (c *Container) MailRenderer() *mailer.Renderer {
	return c.email.renderer.get(func() *mailer.Renderer {
		r, err := mailer.NewRenderer(c.Config.Dev)
		if err != nil {
			panic("parsing the email templates: " + err.Error())
		}

		return r
	})
}

// EmailService queues email for the worker. It is disabled (Enqueue
// returns email.ErrDisabled) without APP_SMTP_*.
func (c *Container) EmailService() *email.Service {
	return c.email.service.get(func() *email.Service {
		d := email.Deps{
			Store:    emailrepo.New(c.dbtx()),
			Renderer: c.MailRenderer(),
			Build:    mailer.Build,
			Files:    c.Files(),
			Logger:   c.Logger(),
		}

		if s := c.Config.SMTP; s.Enabled() && c.Config.PublicURL != nil {
			d.PublicURL = c.Config.PublicURL
			d.From = mailer.Address{Address: s.FromAddress, Name: s.FromName}
			d.Sender = mailer.NewSMTPSender(s, c.Config.PublicURL.Hostname())
		}

		return email.New(d)
	})
}

// EmailWorker sends queued email in the background; serve starts it and
// it stops (after the mail being sent) when the container closes.
func (c *Container) EmailWorker() *email.Worker {
	return c.email.worker.get(func() *email.Worker {
		w := email.NewWorker(c.EmailService(), email.DefaultWorkerConfig(), c.Logger())
		c.OnClose(w)

		return w
	})
}

// EmailDomains refuses addresses at disposable-mail services, with the
// operator's APP_EMAIL_BLOCKED_DOMAINS and APP_EMAIL_ALLOWED_DOMAINS.
func (c *Container) EmailDomains() *emaildomains.Checker {
	return c.email.domains.get(func() *emaildomains.Checker {
		return emaildomains.New(c.Config.EmailBlockedDomains, c.Config.EmailAllowedDomains)
	})
}

// EmailTokensRepository stores the one-time links mailed to users.
func (c *Container) EmailTokensRepository() *authrepo.EmailTokens {
	return authrepo.NewEmailTokens(c.dbtx())
}

// purger runs the hourly cleanup: expired sessions, then sent or failed
// mail and spent one-time links.
type purger struct {
	auth   *auth.Service
	email  *email.Service
	jobs   *jobs.Registry
	logger *slog.Logger
}

// PurgeExpiredSessions implements auth.Purger.
func (p purger) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	done := p.jobs.Begin(JobSessionPurge)
	n, err := p.auth.PurgeExpiredSessions(ctx)
	done(err)
	if err := p.email.Purge(ctx); err != nil {
		p.logger.Warn("purging old email failed", slog.Any("error", err))
	}

	return n, err
}

func (c *Container) unsubscribeDeps() unsubscribe.Deps {
	d := unsubscribe.Deps{Users: c.UsersService(), Pages: c.MailRenderer()}
	if c.Config.PublicURL != nil {
		d.SiteURL = c.Config.PublicURL.String()
	}

	return d
}

// UnsubscribePageHandler handles GET /email/unsubscribe/{token}.
func (c *Container) UnsubscribePageHandler() sienna.HandlerFunc {
	return unsubscribe.Show(c.unsubscribeDeps())
}

// UnsubscribeHandler handles POST /email/unsubscribe/{token}.
func (c *Container) UnsubscribeHandler() sienna.HandlerFunc {
	return unsubscribe.Unsubscribe(c.unsubscribeDeps())
}

// ResubscribeHandler handles POST /email/resubscribe/{token}.
func (c *Container) ResubscribeHandler() sienna.HandlerFunc {
	return unsubscribe.Resubscribe(c.unsubscribeDeps())
}
