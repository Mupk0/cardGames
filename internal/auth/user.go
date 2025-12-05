// Package auth provides user management functions including registration, authentication,
// and password hashing using bcrypt.
package auth

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	// MinPasswordLength is the minimum required password length
	MinPasswordLength = 6
)

// User represents a user account in the system with authentication and statistics.
type User struct {
	ID           string    // Unique user identifier (UUID)
	Username     string    // Unique username
	Email        *string   // Optional email address
	PasswordHash string    // Bcrypt hashed password
	Wins         int       // Number of games won
	Losses       int       // Number of games lost
	CreatedAt    time.Time // Account creation timestamp
	UpdatedAt    time.Time // Last update timestamp
}

// HashPassword hashes a plain text password using bcrypt with default cost.
// Returns the hashed password string or an error if hashing fails.
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}

// CheckPasswordHash verifies that a plain text password matches a bcrypt hash.
// Returns true if the password matches, false otherwise.
func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// CreateUser creates a new user account with the provided credentials.
// Validates input, hashes the password, and stores the user in the database.
// Returns the created User or an error if validation or database operation fails.
func CreateUser(dbConn *sql.DB, username, email, password string) (*User, error) {
	// Validate input using validation utilities
	if err := util.ValidateUsername(username); err != nil {
		return nil, err
	}
	if err := util.ValidatePassword(password); err != nil {
		return nil, err
	}

	// Hash password
	passwordHash, err := HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	// Generate user ID
	userID := uuid.New().String()

	var emailPtr *string
	if email != "" {
		emailPtr = &email
	}

	// Insert user
	query := `
		INSERT INTO users (id, username, email, password_hash, wins, losses, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 0, 0, now(), now())
		RETURNING created_at, updated_at
	`

	user := &User{
		ID:           userID,
		Username:     username,
		Email:        emailPtr,
		PasswordHash: passwordHash,
	}

	ctx, cancel := db.WithTimeout()
	defer cancel()
	err = db.QueryRowContext(ctx, query, userID, username, emailPtr, passwordHash).Scan(&user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return user, nil
}

// GetUserByUsername retrieves a user from the database by username.
// Returns the User or an error if the user is not found or database operation fails.
func GetUserByUsername(dbConn *sql.DB, username string) (*User, error) {
	user := &User{}
	var email sql.NullString

	ctx, cancel := db.WithTimeout()
	defer cancel()
	query := `SELECT id, username, email, password_hash, wins, losses, created_at, updated_at FROM users WHERE username = $1`
	err := dbConn.QueryRowContext(ctx, query, username).Scan(
		&user.ID,
		&user.Username,
		&email,
		&user.PasswordHash,
		&user.Wins,
		&user.Losses,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("user not found")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	if email.Valid {
		user.Email = &email.String
	}

	return user, nil
}

// GetUserByID retrieves a user from the database by user ID.
// Returns the User or an error if the user is not found or database operation fails.
func GetUserByID(dbConn *sql.DB, userID string) (*User, error) {
	user := &User{}
	var email sql.NullString

	ctx, cancel := db.WithTimeout()
	defer cancel()
	query := `SELECT id, username, email, password_hash, wins, losses, created_at, updated_at FROM users WHERE id = $1`
	err := dbConn.QueryRowContext(ctx, query, userID).Scan(
		&user.ID,
		&user.Username,
		&email,
		&user.PasswordHash,
		&user.Wins,
		&user.Losses,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("user not found")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	if email.Valid {
		user.Email = &email.String
	}

	return user, nil
}

// AuthenticateUser verifies user credentials and returns the user if authentication succeeds.
// Returns an error with generic message "invalid credentials" if authentication fails
// (to prevent username enumeration attacks).
// Uses cached user lookup to reduce database queries.
func AuthenticateUser(dbConn *sql.DB, username, password string) (*User, error) {
	user, err := GetUserByUsernameCached(dbConn, username)
	if err != nil {
		return nil, fmt.Errorf("invalid credentials")
	}

	if !CheckPasswordHash(password, user.PasswordHash) {
		return nil, fmt.Errorf("invalid credentials")
	}

	return user, nil
}

// IncrementWin increments the win counter for a user by 1.
// Updates the updated_at timestamp and invalidates the user cache.
func IncrementWin(dbConn *sql.DB, userID string) error {
	ctx, cancel := db.WithTimeout()
	defer cancel()
	_, err := dbConn.ExecContext(ctx, `
		UPDATE users 
		SET wins = wins + 1, updated_at = now()
		WHERE id = $1
	`, userID)
	if err == nil {
		// Invalidate cache since user stats changed
		InvalidateUserCache(userID)
	}
	return err
}

// IncrementLoss increments the loss counter for a user by 1.
// Updates the updated_at timestamp and invalidates the user cache.
func IncrementLoss(dbConn *sql.DB, userID string) error {
	ctx, cancel := db.WithTimeout()
	defer cancel()
	_, err := dbConn.ExecContext(ctx, `
		UPDATE users 
		SET losses = losses + 1, updated_at = now()
		WHERE id = $1
	`, userID)
	if err == nil {
		// Invalidate cache since user stats changed
		InvalidateUserCache(userID)
	}
	return err
}

// GetUserIDFromPlayerID retrieves the user_id associated with a player_id.
// This is used to link game players to user accounts for statistics tracking.
// Returns the user_id or an error if the player has no associated user.
func GetUserIDFromPlayerID(dbConn *sql.DB, playerID string) (string, error) {
	ctx, cancel := db.WithTimeout()
	defer cancel()
	var userID sql.NullString
	err := dbConn.QueryRowContext(ctx, `SELECT user_id FROM players WHERE id = $1`, playerID).Scan(&userID)
	if err != nil {
		return "", err
	}
	if !userID.Valid {
		return "", fmt.Errorf("player %s has no associated user", playerID)
	}
	return userID.String, nil
}
