package auth

// RegisterRequest is the JSON body for POST /api/register.
type RegisterRequest struct {
	Username  string `json:"username" example:"player_one" description:"3–20 chars, letters, digits, underscore, hyphen"`
	Email     string `json:"email" example:"user@example.com" description:"unique, the case is ignored"`
	Password  string `json:"password" example:"secretpass" description:"8–72 characters"`
	UseCookie bool   `json:"use_cookie,omitempty" description:"put the refresh token into an HttpOnly cookie instead of the response"`
}

// LoginRequest is the JSON body for POST /api/login.
type LoginRequest struct {
	Username  string `json:"username" example:"player_one"`
	Password  string `json:"password" example:"secretpass"`
	UseCookie bool   `json:"use_cookie,omitempty" description:"put the refresh token into an HttpOnly cookie instead of the response"`
}

// GuestRequest is the JSON body for POST /api/guest.
type GuestRequest struct {
	UseCookie bool `json:"use_cookie,omitempty" description:"put the refresh token into an HttpOnly cookie instead of the response"`
}

// RegisterGuestRequest is the JSON body for POST /api/guest/register.
type RegisterGuestRequest struct {
	Username string `json:"username" example:"player_one" description:"3–20 chars, letters, digits, underscore, hyphen"`
	Email    string `json:"email" example:"user@example.com" description:"unique, the case is ignored"`
	Password string `json:"password" example:"secretpass" description:"8–72 characters"`
}

// ForgotPasswordRequest is the JSON body for POST /api/forgot-password.
type ForgotPasswordRequest struct {
	Email  string `json:"email" example:"user@example.com"`
	Locale string `json:"locale,omitempty" example:"en" description:"language of the letter: en (default) or ru"`
}

// ResetPasswordRequest is the JSON body for POST /api/reset-password.
type ResetPasswordRequest struct {
	Token    string `json:"token" description:"from the link in the letter, after #reset="`
	Password string `json:"password" example:"secretpass" description:"8–72 characters"`
}

// ResetPasswordData is returned in JSONResponse.data after a password reset.
type ResetPasswordData struct {
	Username string `json:"username" example:"player_one" description:"empty if it could not be read"`
}

// ResetPasswordResponse documents a successful password reset.
type ResetPasswordResponse struct {
	Status string            `json:"status" example:"ok"`
	Data   ResetPasswordData `json:"data"`
}

// RefreshRequest is the JSON body for POST /api/refresh and /api/logout. Without refresh_token the cookie is used.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token,omitempty"`
	UseCookie    bool   `json:"use_cookie,omitempty" description:"move the token from the body to the cookie"`
}

// AuthSuccessData is returned in JSONResponse.data on successful auth.
type AuthSuccessData struct {
	Token        string `json:"token" example:"eyJhbGciOiJIUzI1NiIs..." description:"access JWT (HS256), 15 minutes by default"`
	RefreshToken string `json:"refresh_token,omitempty" description:"absent if it is in the cookie; opaque, replaced on every refresh"`
	UserID       string `json:"user_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Username     string `json:"username" example:"player_one"`
	Guest        bool   `json:"guest" description:"plays without an account; the name is like guest-48213"`
}

// AuthSuccessResponse documents a successful auth JSON response.
type AuthSuccessResponse struct {
	Status string          `json:"status" example:"ok"`
	Data   AuthSuccessData `json:"data"`
}
