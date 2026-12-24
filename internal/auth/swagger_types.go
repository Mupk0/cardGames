package auth

// RegisterRequest is the JSON body for POST /api/register.
type RegisterRequest struct {
	Username string `json:"username" example:"player_one" description:"3–20 chars, letters, digits, underscore"`
	Email    string `json:"email,omitempty" example:"user@example.com" description:"optional, unique if set"`
	Password string `json:"password" example:"secretpass" description:"8–72 characters"`
}

// LoginRequest is the JSON body for POST /api/login.
type LoginRequest struct {
	Username string `json:"username" example:"player_one"`
	Password string `json:"password" example:"secretpass"`
}

// RefreshRequest is the JSON body for POST /api/refresh.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

// AuthSuccessData is returned in JSONResponse.data on successful auth.
type AuthSuccessData struct {
	Token        string `json:"token" example:"eyJhbGciOiJIUzI1NiIs..." description:"access JWT (HS256), 15 minutes by default"`
	RefreshToken string `json:"refresh_token" description:"opaque, replaced on every refresh"`
	UserID       string `json:"user_id" example:"550e8400-e29b-41d4-a716-446655440000"`
	Username     string `json:"username" example:"player_one"`
}

// AuthSuccessResponse documents a successful auth JSON response.
type AuthSuccessResponse struct {
	Status string          `json:"status" example:"ok"`
	Data   AuthSuccessData `json:"data"`
}

// ErrorResponse documents error JSON responses (4xx/5xx).
type ErrorResponse struct {
	Status  string `json:"status" example:"error"`
	Message string `json:"message" example:"validation or server message"`
}
