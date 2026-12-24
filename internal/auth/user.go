// Package auth provides user management functions including registration, authentication,
// and password hashing using bcrypt.
package auth

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

const (
	// SQL query to select all user fields
	selectUserFields = `SELECT id, username, email, password_hash, wins, losses, rating, created_at, updated_at FROM users`
	// SQL query to insert a new user (default rating must match migrations and internal/rating.DefaultRating)
	insertUserQuery = `
		INSERT INTO users (id, username, email, password_hash, wins, losses, rating, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 0, 0, 1500, now(), now())
		RETURNING created_at, updated_at
	`
)

// User represents a user account in the system with authentication and statistics.
type User struct {
	ID           string    // Unique user identifier (UUID)
	Username     string    // Unique username
	Email        *string   // Optional email address
	PasswordHash string    // Bcrypt hashed password
	Wins         int       // Number of games won
	Losses       int       // Number of games lost
	Rating       int       // Elo-style rating for matchmaking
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
// Spaces around the username and email are removed, so that look-alike accounts cannot be created.
// Validates input, hashes the password, and stores the user in the database.
// Returns the created User or an error if validation or database operation fails.
func CreateUser(username, email, password string) (*User, error) {
	username = strings.TrimSpace(username)
	email = strings.TrimSpace(email)
	if err := util.ValidateUsername(username); err != nil {
		return nil, err
	}
	if err := util.ValidatePassword(password); err != nil {
		return nil, err
	}

	passwordHash, err := HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("could not create account; please try again")
	}

	// Generate user ID
	userID := uuid.New().String()

	var emailPtr *string
	if email != "" {
		emailPtr = &email
	}

	// Insert user
	user := &User{
		ID:           userID,
		Username:     username,
		Email:        emailPtr,
		PasswordHash: passwordHash,
	}

	ctx, cancel := db.WithTimeout()
	defer cancel()
	err = db.QueryRowContext(ctx, insertUserQuery, userID, username, emailPtr, passwordHash).Scan(&user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			if pqErr.Constraint == "users_email_key" {
				return nil, fmt.Errorf("that email is already in use — sign in or use another")
			}
			return nil, fmt.Errorf("that username is already taken — choose another")
		}
		return nil, fmt.Errorf("could not create account; please try again")
	}

	return user, nil
}

// scanUserFromRow scans a user from a database row, handling nullable email field.
func scanUserFromRow(row *sql.Row) (*User, error) {
	user := &User{}
	var email sql.NullString

	err := row.Scan(
		&user.ID,
		&user.Username,
		&email,
		&user.PasswordHash,
		&user.Wins,
		&user.Losses,
		&user.Rating,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("scan user from row: user not found")
	}
	if err != nil {
		return nil, fmt.Errorf("scan user from row: %w", err)
	}

	// Handle nullable email
	if email.Valid {
		user.Email = &email.String
	}

	return user, nil
}

// GetUserByUsername retrieves a user from the database by username.
// Returns the User or an error if the user is not found or database operation fails.
func GetUserByUsername(dbConn *sql.DB, username string) (*User, error) {
	ctx, cancel := db.WithTimeout()
	defer cancel()

	query := selectUserFields + ` WHERE username = $1`
	row := dbConn.QueryRowContext(ctx, query, username)
	user, err := scanUserFromRow(row)
	if err != nil {
		// Don't include the username in the error message to avoid leaking
		// information about which usernames exist in the system.
		return nil, fmt.Errorf("get user by username: %w", err)
	}
	return user, nil
}

// GetUserByID retrieves a user from the database by user ID.
// Returns the User or an error if the user is not found or database operation fails.
func GetUserByID(dbConn *sql.DB, userID string) (*User, error) {
	ctx, cancel := db.WithTimeout()
	defer cancel()

	query := selectUserFields + ` WHERE id = $1`
	row := dbConn.QueryRowContext(ctx, query, userID)
	user, err := scanUserFromRow(row)
	if err != nil {
		return nil, fmt.Errorf("get user by ID (userID=%s): %w", userID, err)
	}
	return user, nil
}

// AuthenticateUser verifies user credentials and returns the user if authentication succeeds.
// Returns an error with generic message "invalid credentials" if authentication fails
// (to prevent username enumeration attacks).
// Uses cached user lookup to reduce database queries.
func AuthenticateUser(dbConn *sql.DB, username, password string) (*User, error) {
	user, err := GetUserByUsernameCached(dbConn, strings.TrimSpace(username))
	if err != nil {
		return nil, fmt.Errorf("invalid credentials")
	}

	if !CheckPasswordHash(password, user.PasswordHash) {
		return nil, fmt.Errorf("invalid credentials")
	}

	return user, nil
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
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("get user ID from player ID: player %s not found", playerID)
		}
		return "", fmt.Errorf("get user ID from player ID (playerID=%s): %w", playerID, err)
	}

	if !userID.Valid {
		return "", fmt.Errorf("player %s has no associated user", playerID)
	}

	return userID.String, nil
}
