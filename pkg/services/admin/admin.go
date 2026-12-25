// Package admin is what the Administracija page shows and does: the
// instance's health, accounts, invites, mail and push delivery, the
// background jobs and the log, and the few actions administrators may
// take (sign a user out, queue failed mail again, run a job now).
//
// It reads accounts and counts, never what a household keeps (see
// repositories/admin).
package admin

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/backups"
	"sitnis/pkg/cache"
	"sitnis/pkg/jobs"
	"sitnis/pkg/logfile"
	"sitnis/pkg/migrate"
	adminrepo "sitnis/pkg/repositories/admin"
)

var (
	// ErrNoLog means the server doesn't write the log file (APP_LOG_DIR).
	ErrNoLog = errors.New("admin: the log file isn't written")
	// ErrNoAudit means the server doesn't write the audit log file.
	ErrNoAudit = errors.New("admin: the audit log file isn't written")
	// ErrNoBackups means there's no report of the backups: the server
	// isn't told where it is (APP_BACKUP_REPORT), or sitnisctl hasn't
	// written it.
	ErrNoBackups = errors.New("admin: no backup report")
	// ErrUnknownJob means no job has the name.
	ErrUnknownJob = errors.New("admin: unknown job")
	// ErrJobNotRunnable means the job can't be started by hand.
	ErrJobNotRunnable = errors.New("admin: this job can't be started by hand")
	// ErrJobRunning means the job is running already.
	ErrJobRunning = errors.New("admin: the job is running")
	// ErrNotRetryable means the mail can't be queued again: it wasn't
	// given up on, its link no longer works, or it's gone.
	ErrNotRetryable = errors.New("admin: the mail can't be sent again")
)

// Store is the admin repository; *repositories/admin.Repository
// implements it.
type Store interface {
	Counts(ctx context.Context, now time.Time) (adminrepo.Counts, error)
	Migrations(ctx context.Context) ([]adminrepo.Migration, error)
	Users(ctx context.Context, q string, now time.Time) ([]adminrepo.User, error)
	Households(ctx context.Context) ([]adminrepo.Household, error)
	Invites(ctx context.Context) ([]adminrepo.Invite, error)
	Mail(ctx context.Context, status adminrepo.MailStatus, now time.Time) ([]adminrepo.Mail, error)
	RetryMail(ctx context.Context, id pgtype.UUID, now time.Time) (int64, error)
	PushServices(ctx context.Context) ([]adminrepo.PushService, error)
	SignOut(ctx context.Context, userID pgtype.UUID) (int64, error)
	JobFacts(ctx context.Context) (adminrepo.JobFacts, error)
	People(ctx context.Context, ids []pgtype.UUID) ([]adminrepo.Person, error)
}

// Features are what the server was configured to do.
type Features struct {
	Email, Push, PriceRefresh, MonthlyReports, Cache, LogFile bool
}

// Deps are the service's collaborators.
type Deps struct {
	Store    Store
	Jobs     *jobs.Registry
	Cache    *cache.Generations
	Features Features
	// LogDir is where the log file is; empty when it isn't written.
	LogDir string
	// AuditDir is where the audit log file is; empty when it isn't
	// written.
	AuditDir string
	// BackupReport is the file sitnisctl reports the backups in; empty
	// when the server isn't told.
	BackupReport string
	Version      string
	// Started is when the server started.
	Started time.Time
	Now     func() time.Time
	// ReadFile reads the system's memory figures (/proc, /sys/fs/cgroup);
	// os.ReadFile when nil. Tests give their own.
	ReadFile func(name string) ([]byte, error)
}

// Service implements the admin page.
type Service struct {
	d Deps
}

// New creates the service.
func New(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}

	if d.Started.IsZero() {
		d.Started = d.Now()
	}

	return &Service{d: d}
}

// Overview is the Pregled tab.
type Overview struct {
	Version  string
	Started  time.Time
	Schema   string
	SchemaAt time.Time
	Features Features
	Counts   adminrepo.Counts
	Cache    []cache.Stats
	// FailedJobs are the jobs whose last run failed.
	FailedJobs []string
	// BackupProblems are the backup repositories in trouble (see
	// backups.Repository.Problem); none when backups aren't reported.
	BackupProblems []BackupProblem
}

// BackupProblem is a backup repository in trouble.
type BackupProblem struct {
	Repository, Problem string
}

// Overview reads the overview.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	now := s.d.Now()
	o := Overview{Version: s.d.Version, Started: s.d.Started, Features: s.d.Features}

	var err error
	if o.Counts, err = s.d.Store.Counts(ctx, now); err != nil {
		return Overview{}, err
	}

	ms, err := s.d.Store.Migrations(ctx)
	if err != nil {
		return Overview{}, err
	}

	var latest migrate.Version
	for _, m := range ms {
		v, err := migrate.ParseVersion(m.Version)
		if err == nil && (o.Schema == "" || v.Compare(latest) > 0) {
			latest, o.Schema, o.SchemaAt = v, m.Version, m.AppliedAt
		}
	}

	if s.d.Cache != nil {
		o.Cache = s.d.Cache.Stats()
	}

	for _, j := range Catalog {
		if st := s.d.Jobs.State(j.Name); st.LastError != "" && !st.Running {
			o.FailedJobs = append(o.FailedJobs, j.Name)
		}
	}

	// The report is a small file; one that can't be read is the backups
	// tab's to show.
	if r, err := s.Backups(); err == nil {
		for _, repo := range r.Repositories {
			if p := repo.Problem(now); p != "" {
				o.BackupProblems = append(o.BackupProblems, BackupProblem{Repository: repo.Name, Problem: p})
			}
		}
	}

	return o, nil
}

// Users lists accounts matching q (email or name; all when empty).
func (s *Service) Users(ctx context.Context, q string) ([]adminrepo.User, error) {
	return s.d.Store.Users(ctx, q, s.d.Now())
}

// Households lists the households.
func (s *Service) Households(ctx context.Context) ([]adminrepo.Household, error) {
	return s.d.Store.Households(ctx)
}

// Invites lists the registration invites.
func (s *Service) Invites(ctx context.Context) ([]adminrepo.Invite, error) {
	return s.d.Store.Invites(ctx)
}

// Mail lists queued or failed mail.
func (s *Service) Mail(ctx context.Context, status adminrepo.MailStatus) ([]adminrepo.Mail, error) {
	return s.d.Store.Mail(ctx, status, s.d.Now())
}

// RetryMail queues a failed mail again; ErrNotRetryable when it can't be.
func (s *Service) RetryMail(ctx context.Context, id pgtype.UUID) error {
	n, err := s.d.Store.RetryMail(ctx, id, s.d.Now())
	if err != nil {
		return err
	}

	if n == 0 {
		return ErrNotRetryable
	}

	return nil
}

// RetryAllMail queues every retryable failed mail again and returns how
// many.
func (s *Service) RetryAllMail(ctx context.Context) (int64, error) {
	return s.d.Store.RetryMail(ctx, pgtype.UUID{}, s.d.Now())
}

// PushServices counts push subscriptions by push service.
func (s *Service) PushServices(ctx context.Context) ([]adminrepo.PushService, error) {
	return s.d.Store.PushServices(ctx)
}

// SignOut ends all of a user's sessions and returns how many there were.
func (s *Service) SignOut(ctx context.Context, userID pgtype.UUID) (int64, error) {
	return s.d.Store.SignOut(ctx, userID)
}

// Job describes a background job.
type Job struct {
	Name string
	// Enabled is false for a job the configuration turned off.
	Enabled bool
	// Tracked is whether the server records its runs (jobs.State); the
	// others are queues, told about by JobFacts.
	Tracked bool
	jobs.State
}

// JobInfo is a job in the catalog.
type JobInfo struct {
	Name    string
	Tracked bool
	enabled func(Features) bool
}

// The job names; the tracked ones match pkg/container's.
const (
	JobRates         = "rates"
	JobPrices        = "prices"
	JobReports       = "monthly_reports"
	JobSubscriptions = "subscription_charges"
	JobCheques       = "cheque_reminders"
	JobDataExports   = "data_exports"
	JobReceipts      = "receipts"
	JobIcons         = "subscription_icons"
	JobEmail         = "email"
	JobSessionPurge  = "session_purge"
)

func always(Features) bool { return true }

// Catalog lists the background jobs, in the order the page shows them.
var Catalog = []JobInfo{
	{JobRates, true, always},
	{JobPrices, true, func(f Features) bool { return f.PriceRefresh }},
	{JobReports, true, func(f Features) bool { return f.MonthlyReports }},
	{JobSubscriptions, true, always},
	{JobCheques, true, always},
	{JobDataExports, false, always},
	{JobReceipts, false, always},
	{JobIcons, false, always},
	{JobEmail, false, func(f Features) bool { return f.Email }},
	{JobSessionPurge, true, always},
}

// Jobs lists the jobs with how they last went, and what the database
// says about them.
func (s *Service) Jobs(ctx context.Context) ([]Job, adminrepo.JobFacts, error) {
	facts, err := s.d.Store.JobFacts(ctx)
	if err != nil {
		return nil, adminrepo.JobFacts{}, err
	}

	out := make([]Job, 0, len(Catalog))
	for _, j := range Catalog {
		job := Job{Name: j.Name, Enabled: j.enabled(s.d.Features), Tracked: j.Tracked}
		if j.Tracked {
			job.State = s.d.Jobs.State(j.Name)
		}

		out = append(out, job)
	}

	return out, facts, nil
}

// RunJob starts a job now, in the background.
func (s *Service) RunJob(name string) error {
	i := slices.IndexFunc(Catalog, func(j JobInfo) bool { return j.Name == name })
	if i < 0 {
		return ErrUnknownJob
	}

	if !Catalog[i].enabled(s.d.Features) {
		return ErrJobNotRunnable
	}

	switch err := s.d.Jobs.Run(name); {
	case errors.Is(err, jobs.ErrUnknown), errors.Is(err, jobs.ErrNotRunnable):
		return ErrJobNotRunnable
	case errors.Is(err, jobs.ErrRunning):
		return ErrJobRunning
	default:
		return err
	}
}

// Backups reads the report of the server's backups.
func (s *Service) Backups() (backups.Report, error) {
	if s.d.BackupReport == "" {
		return backups.Report{}, ErrNoBackups
	}

	r, err := backups.Read(s.d.BackupReport, time.Local)
	if errors.Is(err, backups.ErrNoReport) {
		return backups.Report{}, ErrNoBackups
	}

	return r, err
}

// Logs reads the log file.
func (s *Service) Logs(q logfile.Query) (logfile.Page, error) {
	if s.d.LogDir == "" {
		return logfile.Page{}, ErrNoLog
	}

	return logfile.Read(s.d.LogDir, q)
}
