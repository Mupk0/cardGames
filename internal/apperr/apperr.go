// Package apperr defines errors that are shown to users. Clients translate them by code.
package apperr

import (
	"encoding/json"
	"errors"
	"net/http"
)

// Params are values for the translated text, e.g. the minimum length of a password.
type Params map[string]any

// Error is an error whose text may be sent to a client.
type Error struct {
	Code    string
	Message string // in English, for developers and clients without a translation
	Params  Params
}

func (e *Error) Error() string { return e.Message }

// New returns an error without parameters.
func New(code, message string) *Error { return &Error{Code: code, Message: message} }

// With returns an error whose translation needs params.
func With(code string, params Params, message string) *Error {
	return &Error{Code: code, Message: message, Params: params}
}

// From returns the error to send to a client. The text of other errors may contain internal details, so
// it is replaced.
func From(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return New(ServerError, "Something went wrong; please try again")
}

// Response is the JSON body of an HTTP error.
type Response struct {
	Status  string `json:"status" example:"error"`
	Code    string `json:"code" example:"password_too_short"`
	Message string `json:"message" example:"password must be at least 8 characters long"`
	Params  Params `json:"params,omitempty" swaggertype:"object"`
}

// Write sends err as an HTTP response in JSON.
func Write(w http.ResponseWriter, status int, err error) {
	e := From(err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Response{Status: "error", Code: e.Code, Message: e.Message, Params: e.Params})
}

// AuthStatus returns the HTTP status for an error of a check who sends a request: 503 if the check itself has failed,
// so that the client does not sign the player out, 403 if a guest needs an account, and 401 otherwise.
func AuthStatus(err error) int {
	var e *Error
	if errors.As(err, &e) {
		switch e.Code {
		case ServerError:
			return http.StatusServiceUnavailable
		case AccountRequired:
			return http.StatusForbidden
		}
	}
	return http.StatusUnauthorized
}

// WriteAuth answers a request that was refused by such a check, see AuthStatus.
func WriteAuth(w http.ResponseWriter, err error) {
	status := AuthStatus(err)
	if status == http.StatusUnauthorized {
		err = New(SessionExpired, "Invalid or expired access token")
	}
	Write(w, status, err)
}
