package auth

import (
	"encoding/json"
	"mime"
	"net/http"
	"time"

	"github.com/Mupk0/cardsGo/internal/util"
)

const (
	refreshCookieName = "refresh_token"
	refreshCookiePath = "/api"
)

// CookieOptions configures the refresh cookie.
type CookieOptions struct {
	Secure bool // the site is served over HTTPS only
	// SameSite is Strict by default. None allows a client on another site and requires Secure; other sites
	// still cannot use the cookie, see isJSONRequest.
	SameSite http.SameSite
}

func (h *Handlers) setRefreshCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    value,
		Path:     refreshCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.cookies.Secure,
		SameSite: h.cookies.SameSite,
		// Browsers that block third-party cookies accept those bound to the site of the client.
		Partitioned: h.cookies.SameSite == http.SameSiteNoneMode,
	})
}

// isJSONRequest reports whether the body is declared as JSON. Requests that work with the cookie must
// be: another site cannot send such a request without CORS permission, unlike a plain HTML form.
func isJSONRequest(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}

func writeError(w http.ResponseWriter, code int, message string) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(JSONResponse{Status: "error", Message: message})
}

// writeSession sends a new pair of tokens. With useCookie the refresh token goes only to an HttpOnly
// cookie, so that scripts on the page cannot read it.
func (h *Handlers) writeSession(w http.ResponseWriter, r *http.Request, code int, event string, user *User, access, refresh string, useCookie bool) {
	data := map[string]interface{}{
		"token":    access,
		"user_id":  user.ID,
		"username": user.Username,
	}
	if useCookie {
		h.setRefreshCookie(w, refresh, int(h.accounts.refreshTTL/time.Second))
	} else {
		data["refresh_token"] = refresh
	}
	w.Header().Set("Cache-Control", "no-store")
	util.LogInfoContext(r.Context(), "Refresh token issued", "event", event, "user_id", user.ID, "ip", util.RequestIP(r), "cookie", useCookie)
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(JSONResponse{Status: "ok", Data: data})
}
