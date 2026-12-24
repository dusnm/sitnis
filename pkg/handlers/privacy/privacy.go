// Package privacy serves what the privacy notice needs from the server:
// who runs the instance and how long it keeps what. It needs no sign-in.
package privacy

import (
	"net/http"
	"time"

	"github.com/dusnm/sienna"

	dto "sitnis/pkg/dto/privacy"
	"sitnis/pkg/models"
	authsvc "sitnis/pkg/services/auth"
)

// Operator is who runs the instance (config.Operator converts to it);
// each field may be empty.
type Operator struct {
	Name, Contact, Country string
}

// SentMailDays is how long sent and undeliverable mail is kept: the
// email repository's Purge deletes it after 30 days.
const SentMailDays = 30

// LogRotation is the access logs' rotation in the Docker deployment
// (docker/prod/docker-compose.yml) and of the app's own log files
// (pkg/logfile), which the admin page reads.
const LogRotation = "Docker json-file and the app's log and audit log files (APP_LOG_DIR): 5 files of up to 10 MB, the oldest deleted; the app's also after 14 days"

// Get handles GET /api/v1/privacy.
//
//	@Summary		Privacy notice details
//	@Description	Who runs this instance (the controller of its users' personal data; omitted when the operator hasn't named themselves) and how long the server keeps sessions, sent mail, data exports and access logs. Everything else is kept until the user deletes it or their account. No sign-in needed.
//	@Tags			privacy
//	@Produce		json
//	@Success		200	{object}	apidoc.Envelope{data=dto.Privacy}
//	@Router			/api/v1/privacy [get]
func Get(op Operator) sienna.HandlerFunc {
	out := dto.Privacy{
		Retention: dto.Retention{
			SessionDays:  days(authsvc.SessionLifetime),
			SentMailDays: SentMailDays,
			ExportDays:   days(models.DataExportTTL),
			LogRotation:  LogRotation,
		},
	}
	if op != (Operator{}) {
		out.Operator = &dto.Operator{Name: op.Name, Contact: op.Contact, Country: op.Country}
	}

	return func(w http.ResponseWriter, _ *http.Request) error {
		return sienna.OK(w, out)
	}
}

// days is d in whole days.
func days(d time.Duration) int { return int(d / (24 * time.Hour)) }
