// Package admin holds the API types of the admin page (/api/v1/admin).
package admin

import (
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"sitnis/pkg/backups"
	"sitnis/pkg/dto"
	"sitnis/pkg/jobs"
	"sitnis/pkg/logfile"
	adminrepo "sitnis/pkg/repositories/admin"
	adminsvc "sitnis/pkg/services/admin"
)

// timeOf formats t, or "" for the zero time.
func timeOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.UTC().Format(time.RFC3339)
}

func dateOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.Format(time.DateOnly)
}

func idOf(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}

	return dto.FormatID(id)
}

// createdOf is when a UUIDv7 was made.
func createdOf(id pgtype.UUID) string {
	if !id.Valid || id.Bytes[6]>>4 != 7 {
		return ""
	}

	ms := int64(id.Bytes[0])<<40 | int64(id.Bytes[1])<<32 | int64(id.Bytes[2])<<24 |
		int64(id.Bytes[3])<<16 | int64(id.Bytes[4])<<8 | int64(id.Bytes[5])

	return timeOf(time.UnixMilli(ms))
}

// Features are what the server was configured to do.
type Features struct {
	Email          bool `json:"email"`
	Push           bool `json:"push"`
	PriceRefresh   bool `json:"price_refresh"`
	MonthlyReports bool `json:"monthly_reports"`
	Cache          bool `json:"cache"`
	LogFile        bool `json:"log_file"`
} //	@name	AdminFeatures

// Counts are the instance's numbers.
type Counts struct {
	Users             int   `json:"users"`
	VerifiedUsers     int   `json:"verified_users"`
	Admins            int   `json:"admins"`
	Households        int   `json:"households"`
	ActiveSessions    int   `json:"active_sessions"`
	PushSubscriptions int   `json:"push_subscriptions"`
	Expenses          int   `json:"expenses"`
	DatabaseBytes     int64 `json:"database_bytes"`
	ReportFiles       int   `json:"report_files"`
	ReportBytes       int64 `json:"report_bytes"`
	ExportFiles       int   `json:"export_files"`
	ExportBytes       int64 `json:"export_bytes"`
	Photos            int   `json:"photos"`
	MailQueued        int   `json:"mail_queued"`
	MailFailed        int   `json:"mail_failed"`
	// MailSent is mail sent in the last 30 days.
	MailSent int `json:"mail_sent"`
	// ExportsStuck are data exports pending for over an hour.
	ExportsStuck  int `json:"exports_stuck"`
	ExportsFailed int `json:"exports_failed"`
} //	@name	AdminCounts

// CacheStats is one kind of cached read since the server started.
type CacheStats struct {
	Kind    string `json:"kind" example:"report"`
	Entries int    `json:"entries"`
	Hits    int64  `json:"hits"`
	Misses  int64  `json:"misses"`
} //	@name	AdminCacheStats

// Overview is GET /api/v1/admin/overview.
type Overview struct {
	// Version is the server's release; empty for a development build.
	Version   string `json:"version" example:"1.9.0"`
	StartedAt string `json:"started_at" format:"date-time"`
	// Schema is the latest upgrade script the database has had.
	Schema    string       `json:"schema" example:"1.9.0"`
	SchemaAt  string       `json:"schema_at,omitempty" format:"date-time"`
	Features  Features     `json:"features"`
	Counts    Counts       `json:"counts"`
	Cache     []CacheStats `json:"cache"`
	FailedJob []string     `json:"failed_jobs"`
	// BackupProblems are the backup repositories in trouble.
	BackupProblems []BackupProblem `json:"backup_problems"`
} //	@name	AdminOverview

// BackupProblem is a backup repository in trouble: unreadable (borg
// couldn't list it), failed (the last backup failed), none (no backups)
// or stale (the newest is more than 36 hours old).
type BackupProblem struct {
	Repository string `json:"repository" enums:"local,offsite"`
	Problem    string `json:"problem" enums:"unreadable,failed,none,stale"`
} //	@name	AdminBackupProblem

// FromOverview converts the overview.
func FromOverview(o adminsvc.Overview) Overview {
	c := o.Counts
	out := Overview{
		Version: o.Version, StartedAt: timeOf(o.Started), Schema: o.Schema, SchemaAt: timeOf(o.SchemaAt),
		Features: Features(o.Features),
		Counts: Counts{
			Users: c.Users, VerifiedUsers: c.VerifiedUsers, Admins: c.Admins, Households: c.Households,
			ActiveSessions: c.ActiveSessions, PushSubscriptions: c.PushSubscriptions, Expenses: c.Expenses,
			DatabaseBytes: c.DatabaseBytes, ReportFiles: c.ReportFiles, ReportBytes: c.ReportBytes,
			ExportFiles: c.ExportFiles, ExportBytes: c.ExportBytes, Photos: c.Photos,
			MailQueued: c.MailQueued, MailFailed: c.MailFailed, MailSent: c.MailSent,
			ExportsStuck: c.ExportsStuck, ExportsFailed: c.ExportsFailed,
		},
		Cache:          make([]CacheStats, 0, len(o.Cache)),
		FailedJob:      append([]string{}, o.FailedJobs...),
		BackupProblems: make([]BackupProblem, 0, len(o.BackupProblems)),
	}

	for _, p := range o.BackupProblems {
		out.BackupProblems = append(out.BackupProblems, BackupProblem{Repository: p.Repository, Problem: p.Problem})
	}

	for _, s := range o.Cache {
		out.Cache = append(out.Cache, CacheStats(s))
	}

	return out
}

// User is an account as administrators see it.
type User struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	DisplayName   string `json:"display_name"`
	CreatedAt     string `json:"created_at" format:"date-time"`
	EmailVerified bool   `json:"email_verified"`
	TOTP          bool   `json:"totp"`
	Admin         bool   `json:"admin"`
	HouseholdID   string `json:"household_id,omitempty"`
	// HouseholdMembers counts the household's members, the user included.
	HouseholdMembers int `json:"household_members"`
	// Sessions are the user's signed-in devices.
	Sessions int `json:"sessions"`
	// LastActiveAt is when a session of the user's was last refreshed
	// (to within a few minutes); absent without sessions.
	LastActiveAt string `json:"last_active_at,omitempty" format:"date-time"`
	// PushDevices are devices that get push notifications.
	PushDevices int `json:"push_devices"`
} //	@name	AdminUser

// Users is GET /api/v1/admin/users.
type Users struct {
	Users []User `json:"users"`
	// Limit is the most listed at once; narrow the search for others.
	Limit int `json:"limit" example:"500"`
} //	@name	AdminUsers

// FromUsers converts users; lifetime is how long a session lasts from
// its last refresh.
func FromUsers(us []adminrepo.User, lifetime time.Duration) Users {
	out := Users{Users: make([]User, 0, len(us)), Limit: adminrepo.MaxUsers}
	for _, u := range us {
		var last time.Time
		if !u.SessionExpires.IsZero() {
			last = u.SessionExpires.Add(-lifetime)
		}

		out.Users = append(out.Users, User{
			ID: idOf(u.ID), Email: u.Email, DisplayName: u.DisplayName, CreatedAt: createdOf(u.ID),
			EmailVerified: u.EmailVerified, TOTP: u.TOTP, Admin: u.Admin, HouseholdID: idOf(u.HouseholdID),
			HouseholdMembers: u.HouseholdMembers, Sessions: u.Sessions, LastActiveAt: timeOf(last),
			PushDevices: u.Devices,
		})
	}

	return out
}

// Household is a household: who is in it and how much it holds.
type Household struct {
	ID        string   `json:"id"`
	CreatedAt string   `json:"created_at" format:"date-time"`
	Members   []string `json:"members"`
	// Expenses and Subscriptions are counts; nothing else of a
	// household's data is shown to administrators.
	Expenses      int `json:"expenses"`
	Subscriptions int `json:"subscriptions"`
} //	@name	AdminHousehold

// Households is GET /api/v1/admin/households.
type Households struct {
	Households []Household `json:"households"`
} //	@name	AdminHouseholds

// FromHouseholds converts households.
func FromHouseholds(hs []adminrepo.Household) Households {
	out := Households{Households: make([]Household, 0, len(hs))}
	for _, h := range hs {
		out.Households = append(out.Households, Household{
			ID: idOf(h.ID), CreatedAt: timeOf(h.CreatedAt), Members: append([]string{}, h.Members...),
			Expenses: h.Expenses, Subscriptions: h.Subscriptions,
		})
	}

	return out
}

// Invite is a registration invite.
type Invite struct {
	ID     string `json:"id"`
	Status string `json:"status" enums:"unused,used,revoked"`
	// CreatedBy is the inviter's display name; empty for invites made on
	// the server (sitnis invite).
	CreatedBy string `json:"created_by"`
	CreatedAt string `json:"created_at" format:"date-time"`
	UsedBy    string `json:"used_by,omitempty"`
	UsedAt    string `json:"used_at,omitempty" format:"date-time"`
	RevokedAt string `json:"revoked_at,omitempty" format:"date-time"`
} //	@name	AdminInvite

// Invites is GET /api/v1/admin/invites.
type Invites struct {
	Invites []Invite `json:"invites"`
	Limit   int      `json:"limit" example:"500"`
} //	@name	AdminInvites

// FromInvites converts invites.
func FromInvites(is []adminrepo.Invite) Invites {
	out := Invites{Invites: make([]Invite, 0, len(is)), Limit: adminrepo.MaxInvites}
	for _, i := range is {
		status := "unused"
		switch {
		case !i.UsedAt.IsZero():
			status = "used"
		case !i.RevokedAt.IsZero():
			status = "revoked"
		}

		out.Invites = append(out.Invites, Invite{
			ID: idOf(i.ID), Status: status, CreatedBy: i.CreatedBy, CreatedAt: timeOf(i.CreatedAt),
			UsedBy: i.UsedBy, UsedAt: timeOf(i.UsedAt), RevokedAt: timeOf(i.RevokedAt),
		})
	}

	return out
}

// Mail is an outgoing mail, without its subject, text or links.
type Mail struct {
	ID            string `json:"id"`
	Kind          string `json:"kind" example:"verify"`
	To            string `json:"to" example:"ana@example.com"`
	Attempts      int    `json:"attempts"`
	NextAttemptAt string `json:"next_attempt_at,omitempty" format:"date-time"`
	FailedAt      string `json:"failed_at,omitempty" format:"date-time"`
	LastError     string `json:"last_error,omitempty"`
	CreatedAt     string `json:"created_at" format:"date-time"`
	// Retryable is whether it can be queued again (POST .../retry).
	Retryable bool `json:"retryable"`
} //	@name	AdminMail

// MailList is GET /api/v1/admin/email.
type MailList struct {
	Mail  []Mail `json:"mail"`
	Limit int    `json:"limit" example:"200"`
	// Email is false when the server doesn't send mail (APP_SMTP_*).
	Email bool `json:"email"`
} //	@name	AdminMailList

// FromMail converts mail.
func FromMail(ms []adminrepo.Mail, failed, enabled bool) MailList {
	out := MailList{Mail: make([]Mail, 0, len(ms)), Limit: adminrepo.MaxMail, Email: enabled}
	for _, m := range ms {
		next := ""
		if !failed {
			next = timeOf(m.NextAttemptAt)
		}

		out.Mail = append(out.Mail, Mail{
			ID: idOf(m.ID), Kind: m.Kind, To: m.To, Attempts: m.Attempts, NextAttemptAt: next,
			FailedAt: timeOf(m.FailedAt), LastError: m.LastError, CreatedAt: timeOf(m.CreatedAt),
			Retryable: m.Retryable,
		})
	}

	return out
}

// Retried is POST /api/v1/admin/email/retry.
type Retried struct {
	// Queued is how many mails were queued again.
	Queued int64 `json:"queued"`
} //	@name	AdminMailRetried

// PushService counts the push subscriptions going through a push
// service.
type PushService struct {
	Host  string `json:"host" example:"fcm.googleapis.com"`
	Count int    `json:"count"`
} //	@name	AdminPushService

// Push is GET /api/v1/admin/push.
type Push struct {
	Services []PushService `json:"services"`
	// Enabled is false when the server doesn't push (APP_VAPID_*).
	Enabled bool `json:"enabled"`
} //	@name	AdminPush

// FromPush converts push services.
func FromPush(ps []adminrepo.PushService, enabled bool) Push {
	out := Push{Services: make([]PushService, 0, len(ps)), Enabled: enabled}
	for _, p := range ps {
		out.Services = append(out.Services, PushService(p))
	}

	return out
}

// SignedOut is POST /api/v1/admin/users/{id}/sign-out.
type SignedOut struct {
	// Sessions is how many sessions were ended.
	Sessions int64 `json:"sessions"`
} //	@name	AdminSignedOut

// Job is a background job.
type Job struct {
	Name    string `json:"name" enums:"rates,prices,monthly_reports,subscription_charges,cheque_reminders,data_exports,receipts,subscription_icons,email,session_purge"`
	Enabled bool   `json:"enabled"`
	// Tracked is whether the server records its runs (the fields below);
	// the others are queues.
	Tracked bool `json:"tracked"`
	// Runnable is whether POST .../run can start it.
	Runnable   bool   `json:"runnable"`
	Running    bool   `json:"running"`
	LastStart  string `json:"last_start,omitempty" format:"date-time"`
	LastFinish string `json:"last_finish,omitempty" format:"date-time"`
	LastError  string `json:"last_error,omitempty"`
	// Runs and Failures count finished runs since the server started.
	Runs     int `json:"runs"`
	Failures int `json:"failures"`
} //	@name	AdminJob

// PriceSource is a price list's last download.
type PriceSource struct {
	Source     string `json:"source"`
	CheckedAt  string `json:"checked_at" format:"date-time"`
	ImportedAt string `json:"imported_at,omitempty" format:"date-time"`
	LastError  string `json:"last_error,omitempty"`
} //	@name	AdminPriceSource

// Facts are what the database says about the jobs.
type Facts struct {
	// RatesDate is the latest exchange rate list's date.
	RatesDate      string `json:"rates_date,omitempty" format:"date"`
	RatesFetchedAt string `json:"rates_fetched_at,omitempty" format:"date-time"`
	// The latest price list refresh run.
	PricesStartedAt   string        `json:"prices_started_at,omitempty" format:"date-time"`
	PricesFinishedAt  string        `json:"prices_finished_at,omitempty" format:"date-time"`
	PricesChecked     int           `json:"prices_checked"`
	PricesImported    int           `json:"prices_imported"`
	PricesFailed      int           `json:"prices_failed"`
	PricesCategorized int           `json:"prices_categorized"`
	PriceSources      []PriceSource `json:"price_sources"`
	// ReportsMonth is the latest month with monthly reports (its first
	// day), ReportsMade how many were made for it.
	ReportsMonth    string `json:"reports_month,omitempty" format:"date"`
	ReportsMade     int    `json:"reports_made"`
	ExportsPending  int    `json:"exports_pending"`
	ExportsFailed   int    `json:"exports_failed"`
	ExportError     string `json:"export_error,omitempty"`
	ReceiptsPending int    `json:"receipts_pending"`
	IconsPending    int    `json:"icons_pending"`
} //	@name	AdminJobFacts

// Jobs is GET /api/v1/admin/jobs.
type Jobs struct {
	Jobs  []Job `json:"jobs"`
	Facts Facts `json:"facts"`
} //	@name	AdminJobs

// FromJobs converts the jobs.
func FromJobs(js []adminsvc.Job, f adminrepo.JobFacts) Jobs {
	out := Jobs{Jobs: make([]Job, 0, len(js))}
	for _, j := range js {
		out.Jobs = append(out.Jobs, fromJob(j.Name, j.Enabled, j.Tracked, j.State))
	}

	p := f.PriceRefresh
	out.Facts = Facts{
		RatesDate: dateOf(f.RatesDate), RatesFetchedAt: timeOf(f.RatesFetchedAt),
		PricesStartedAt: timeOf(p.StartedAt), PricesFinishedAt: timeOf(p.FinishedAt),
		PricesChecked: p.Checked, PricesImported: p.Imported, PricesFailed: p.Failed, PricesCategorized: p.Categorized,
		PriceSources: make([]PriceSource, 0, len(f.PriceSources)),
		ReportsMonth: dateOf(f.ReportsMonth), ReportsMade: f.ReportsMade,
		ExportsPending: f.ExportsPending, ExportsFailed: f.ExportsFailed, ExportError: f.ExportError,
		ReceiptsPending: f.ReceiptsPending, IconsPending: f.IconsPending,
	}

	for _, s := range f.PriceSources {
		out.Facts.PriceSources = append(out.Facts.PriceSources, PriceSource{
			Source: s.Source, CheckedAt: timeOf(s.CheckedAt), ImportedAt: timeOf(s.ImportedAt), LastError: s.LastError,
		})
	}

	return out
}

func fromJob(name string, enabled, tracked bool, s jobs.State) Job {
	return Job{
		Name: name, Enabled: enabled, Tracked: tracked, Runnable: s.Runnable && enabled, Running: s.Running,
		LastStart: timeOf(s.LastStart), LastFinish: timeOf(s.LastFinish), LastError: s.LastError,
		Runs: s.Runs, Failures: s.Failures,
	}
}

// LogRecord is a record of the application log.
type LogRecord struct {
	Time    string `json:"time" format:"date-time"`
	Level   string `json:"level" example:"WARN"`
	Message string `json:"message" example:"mail not sent; will retry"`
	// Attrs are the record's other fields, with secrets blanked.
	Attrs map[string]any `json:"attrs"`
} //	@name	AdminLogRecord

// Logs is GET /api/v1/admin/logs.
type Logs struct {
	// Enabled is false when the server doesn't keep the log file
	// (APP_LOG_DIR); Records is empty then.
	Enabled bool        `json:"enabled"`
	Records []LogRecord `json:"records"`
	// Before, when More, is the before= of the next (older) page.
	Before string `json:"before,omitempty" format:"date-time"`
	More   bool   `json:"more"`
} //	@name	AdminLogs

// FromLogs converts a page of the log.
func FromLogs(p logfile.Page) Logs {
	out := Logs{Enabled: true, Records: make([]LogRecord, 0, len(p.Records)), More: p.More}
	for _, r := range p.Records {
		out.Records = append(out.Records, LogRecord{
			Time: r.Time.UTC().Format(time.RFC3339Nano), Level: r.Level, Message: r.Message, Attrs: r.Attrs,
		})
	}

	if p.More && len(p.Records) > 0 {
		out.Before = p.Records[len(p.Records)-1].Time.UTC().Format(time.RFC3339Nano)
	}

	return out
}

// BackupArchive is one backup.
type BackupArchive struct {
	Name  string `json:"name" example:"daily-2026-12-25T03-30-10"`
	Start string `json:"start" format:"date-time"`
	// Tag is why it was made: daily (the timer), pre-upgrade-X.Y.Z
	// (before an upgrade), or another sitnisctl backup --tag.
	Tag string `json:"tag" example:"daily"`
} //	@name	AdminBackupArchive

// BackupLatest is the newest archive's details.
type BackupLatest struct {
	Name            string  `json:"name"`
	Start           string  `json:"start" format:"date-time"`
	End             string  `json:"end,omitempty" format:"date-time"`
	DurationSeconds float64 `json:"duration_seconds"`
	// OriginalBytes is the database dump and stored files; CompressedBytes
	// them compressed; AddedBytes what this archive alone added to the
	// repository.
	OriginalBytes   int64 `json:"original_bytes"`
	CompressedBytes int64 `json:"compressed_bytes"`
	AddedBytes      int64 `json:"added_bytes"`
	Files           int64 `json:"files"`
} //	@name	AdminBackupLatest

// BackupRepository is one borg repository.
type BackupRepository struct {
	Name string `json:"name" enums:"local,offsite"`
	// Outcome is how the run that wrote the report went here; empty when
	// it only reported (sitnisctl backup-report).
	Outcome string `json:"outcome,omitempty" enums:"ok,failed"`
	// Readable is false when borg couldn't list it; Archives is empty
	// then.
	Readable bool `json:"readable"`
	// StoredBytes is what the repository takes on disk, compressed and
	// deduplicated; TotalBytes what its archives hold uncompressed. 0
	// when unknown.
	StoredBytes int64           `json:"stored_bytes"`
	TotalBytes  int64           `json:"total_bytes"`
	Latest      *BackupLatest   `json:"latest,omitempty"`
	Archives    []BackupArchive `json:"archives"`
} //	@name	AdminBackupRepository

// Backups is GET /api/v1/admin/backups.
type Backups struct {
	// Available is false when there is no report (backups aren't set up,
	// or the server isn't told where the report is).
	Available bool `json:"available"`
	// WrittenAt is when sitnisctl wrote the report.
	WrittenAt string `json:"written_at,omitempty" format:"date-time"`
	// KeepWithin is how long backups are kept, e.g. 30d.
	KeepWithin   string             `json:"keep_within,omitempty" example:"30d"`
	Repositories []BackupRepository `json:"repositories"`
} //	@name	AdminBackups

// archiveTag is the part of an archive's name before its date
// (daily-2026-12-25T03-30-10 → daily).
var archiveDate = regexp.MustCompile(`-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}$`)

func archiveTag(name string) string {
	if loc := archiveDate.FindStringIndex(name); loc != nil && loc[0] > 0 {
		return name[:loc[0]]
	}

	return name
}

// FromBackups converts the backups' report.
func FromBackups(r backups.Report) Backups {
	out := Backups{
		Available: true, WrittenAt: timeOf(r.WrittenAt), KeepWithin: r.KeepWithin,
		Repositories: make([]BackupRepository, 0, len(r.Repositories)),
	}

	for _, repo := range r.Repositories {
		br := BackupRepository{
			Name: repo.Name, Outcome: repo.Outcome, Readable: repo.Readable,
			StoredBytes: repo.StoredSize, TotalBytes: repo.TotalSize,
			Archives: make([]BackupArchive, 0, len(repo.Archives)),
		}

		for _, a := range repo.Archives {
			br.Archives = append(br.Archives, BackupArchive{Name: a.Name, Start: timeOf(a.Start), Tag: archiveTag(a.Name)})
		}

		if l := repo.Latest; l != nil {
			br.Latest = &BackupLatest{
				Name: l.Name, Start: timeOf(l.Start), End: timeOf(l.End), DurationSeconds: l.Duration.Seconds(),
				OriginalBytes: l.OriginalSize, CompressedBytes: l.CompressedSize, AddedBytes: l.DeduplicatedSize, Files: l.Files,
			}
		}

		out.Repositories = append(out.Repositories, br)
	}

	return out
}

// Memory is what the server's process uses now, for the admin page's
// live chart (polled every few seconds).
type Memory struct {
	At string `json:"at" format:"date-time"`
	// HeapBytes is the heap's live objects and garbage not yet collected.
	HeapBytes uint64 `json:"heap_bytes"`
	// RuntimeBytes is what the Go runtime holds from the system.
	RuntimeBytes uint64 `json:"runtime_bytes"`
	// RSSBytes is the process's resident memory; 0 when the system
	// doesn't say (no /proc).
	RSSBytes uint64 `json:"rss_bytes"`
	// LimitBytes is the container's memory limit (or GOMEMLIMIT); 0 when
	// there is none.
	LimitBytes uint64 `json:"limit_bytes"`
	Goroutines uint64 `json:"goroutines"`
	GCRuns     uint64 `json:"gc_runs"`
} //	@name	AdminMemory

// FromMemory converts a memory reading.
func FromMemory(m adminsvc.Memory) Memory {
	return Memory{
		At: m.At.UTC().Format(time.RFC3339Nano), HeapBytes: m.Heap, RuntimeBytes: m.Runtime, RSSBytes: m.RSS,
		LimitBytes: m.Limit, Goroutines: m.Goroutines, GCRuns: m.GCRuns,
	}
}

// AuditUser is a user an audit event mentions.
type AuditUser struct {
	ID string `json:"id" format:"uuid"`
	// Email and Name are empty when the user has been deleted.
	Email string `json:"email,omitempty"`
	Name  string `json:"name,omitempty"`
} //	@name	AdminAuditUser

// AuditEvent is an event of the audit log.
type AuditEvent struct {
	Time string `json:"time" format:"date-time"`
	// Action is what was done, e.g. auth.login or admin.users.sign_out.
	Action  string `json:"action" example:"admin.users.sign_out"`
	Outcome string `json:"outcome" enums:"success,denied,failure"`
	Reason  string `json:"reason,omitempty" example:"invalid credentials"`
	// Actor is who did it; absent when no one was signed in.
	Actor *AuditUser `json:"actor,omitempty"`
	// User is the user acted on, when there is one.
	User   *AuditUser `json:"user,omitempty"`
	IP     string     `json:"ip,omitempty"`
	Method string     `json:"method,omitempty"`
	Path   string     `json:"path,omitempty"`
	Status int        `json:"status,omitempty"`
	// RequestID matches the request's line in the application log.
	RequestID string `json:"request_id,omitempty"`
	// Details are what the handler added (e.g. how many sessions ended).
	Details map[string]any `json:"details,omitempty"`
} //	@name	AdminAuditEvent

// Audit is GET /api/v1/admin/audit.
type Audit struct {
	// Enabled is false when the server doesn't keep the audit log file
	// (APP_LOG_DIR); Events is empty then.
	Enabled bool         `json:"enabled"`
	Events  []AuditEvent `json:"events"`
	// Before, when More, is the before= of the next (older) page.
	Before string `json:"before,omitempty" format:"date-time"`
	More   bool   `json:"more"`
} //	@name	AdminAudit

// FromAudit converts a page of the audit log.
func FromAudit(p adminsvc.AuditPage) Audit {
	out := Audit{Enabled: true, Events: make([]AuditEvent, 0, len(p.Events)), More: p.More}
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	user := func(n adminsvc.Named) *AuditUser {
		if !n.ID.Valid {
			return nil
		}

		return &AuditUser{ID: n.ID.String(), Email: n.Email, Name: n.Name}
	}

	for _, e := range p.Events {
		a := e.Attrs
		ev := AuditEvent{
			Time: e.Time.UTC().Format(time.RFC3339Nano), Action: str(a, "action"), Outcome: str(a, "outcome"),
			Reason: str(a, "reason"), Actor: user(e.Actor), User: user(e.User), IP: str(a, "ip"),
			Method: str(a, "method"), Path: str(a, "path"), RequestID: str(a, "request_id"),
		}
		if n, ok := a["status"].(float64); ok {
			ev.Status = int(n)
		}

		if d, ok := a["details"].(map[string]any); ok && len(d) > 0 {
			ev.Details = d
		}

		out.Events = append(out.Events, ev)
	}

	if p.More && len(p.Events) > 0 {
		out.Before = p.Events[len(p.Events)-1].Time.UTC().Format(time.RFC3339Nano)
	}

	return out
}
