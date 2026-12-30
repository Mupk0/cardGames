// Package clienterrors receives errors that happened in the web client and writes them to the server log.
package clienterrors

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/telemetry"
	"github.com/Mupk0/cardGames/internal/util"
)

const (
	maxBody    = 16 << 10
	maxMessage = 300
	maxStack   = 4000
	maxBrowser = 40
)

// Categories are the ones of the client (web/src/js/errorHandler.ts). They are a metric label, so other
// values are not accepted.
var categories = []string{"game_logic", "rendering", "unknown"}

// Report is an error in the web client. The client removes personal data before sending it.
type Report struct {
	Category string `json:"category" example:"rendering"`
	Message  string `json:"message" example:"Cannot read properties of undefined (reading 'length')"`
	Stack    string `json:"stack,omitempty"`
	Browser  string `json:"browser,omitempty" example:"Firefox 140"`
}

// Handle writes a report to the log. The IP address and the account are deliberately not recorded.
//
//	@Summary		Report a client error
//	@Description	Writes an error of the web client to the server log, without the IP address and the account. Disabled by CLIENT_ERROR_REPORTS=false. Rate limit: 10 requests/minute per IP.
//	@Tags			client
//	@Accept			json
//	@Param			body	body	Report	true	"Error without personal data"
//	@Success		204
//	@Failure		400	{object}	apperr.Response
//	@Failure		405	{object}	apperr.Response
//	@Failure		429	{object}	apperr.Response
//	@Router			/api/client-errors [post]
func Handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		apperr.Write(w, http.StatusMethodNotAllowed, apperr.New(apperr.MethodNotAllowed, "Method not allowed"))
		return
	}
	var report Report
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&report)
	if err != nil || strings.TrimSpace(report.Message) == "" {
		apperr.Write(w, http.StatusBadRequest, apperr.New(apperr.InvalidRequest, "Request body must be JSON with a message"))
		return
	}
	if !slices.Contains(categories, report.Category) {
		report.Category = "unknown"
	}
	telemetry.ClientErrors.WithLabelValues(report.Category).Inc()
	util.LogWarnContext(r.Context(), "Client error",
		"category", report.Category,
		"client_message", truncate(report.Message, maxMessage),
		"stack", truncate(report.Stack, maxStack),
		"browser", truncate(report.Browser, maxBrowser),
	)
	w.WriteHeader(http.StatusNoContent)
}

// truncate limits s to n bytes without leaving a broken character at the end.
func truncate(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(s, "")
}
