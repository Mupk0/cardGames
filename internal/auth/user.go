// Package auth provides user management functions including registration, authentication,
// and password hashing using bcrypt.
package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/rating"
	"github.com/Mupk0/cardGames/internal/util"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

const (
	// SQL query to select all user fields
	selectUserFields = `
		SELECT id, username, email, password_hash, created_at, updated_at, is_guest,
			(SELECT json_object_agg(r.kind, json_build_object('rating', r.rating, 'wins', r.wins, 'losses', r.losses))
			FROM ratings r WHERE r.user_id = users.id)
		FROM users`
	// SQL query to insert a new user
	insertUserQuery = `
		INSERT INTO users (id, username, email, password_hash, created_at, updated_at)
		VALUES ($1, $2, $3, $4, now(), now())
		RETURNING created_at, updated_at
	`
)

// User represents a user account in the system with authentication and statistics.
type User struct {
	ID           string    // Unique user identifier (UUID)
	Username     string    // Unique username
	Email        *string   // Email address in lower case; accounts not made by CreateUser may have none
	PasswordHash string    // Bcrypt hashed password; empty for a guest
	Guest        bool      // Plays without an account, see CreateGuest
	CreatedAt    time.Time // Account creation timestamp
	UpdatedAt    time.Time // Last update timestamp
	// By kind of game, only those with a finished game: see StatsIn. Copies of a user share it, so do not change it
	Ratings map[string]rating.Stats
}

// StatsIn returns the statistics in one kind of game.
func (u *User) StatsIn(kind string) rating.Stats {
	if stats, ok := u.Ratings[kind]; ok {
		return stats
	}
	return rating.Stats{Rating: rating.DefaultRating}
}

// bcryptCost applies to new hashes; older ones are upgraded at the next login. Tests lower it.
var bcryptCost = 12

// dummyHash is compared with the password when the user does not exist, so that the response time does
// not reveal which usernames are registered.
var dummyHash = sync.OnceValue(func() string {
	hash, err := HashPassword("no such user")
	if err != nil {
		util.LogError("Could not create the dummy password hash", err)
	}
	return hash
})

// HashPassword hashes a plain text password using bcrypt.
// Returns the hashed password string or an error if hashing fails.
func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	return string(bytes), err
}

// CheckPasswordHash verifies that a plain text password matches a bcrypt hash.
// Returns true if the password matches, false otherwise.
func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

// CreateUser creates a new user account with the provided credentials.
// Spaces around the username and email are removed, and the email is stored in lower case, so that look-alike
// accounts cannot be created.
// Validates input, hashes the password, and stores the user in the database.
// Returns the created User or an error if validation or database operation fails.
func (a *Accounts) CreateUser(ctx context.Context, username, email, password string) (*User, error) {
	username, email, passwordHash, err := newCredentials(username, email, password)
	if err != nil {
		return nil, err
	}

	// Generate user ID
	userID := uuid.New().String()

	// Insert user
	user := &User{
		ID:           userID,
		Username:     username,
		Email:        &email,
		PasswordHash: passwordHash,
	}

	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()
	err = a.conn.QueryRowContext(ctx, insertUserQuery, userID, username, email, passwordHash).Scan(&user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, saveUserError(err)
	}

	return user, nil
}

// newCredentials checks what a new user has entered. It returns the name and the email as they are stored, and the
// hash of the password.
func newCredentials(username, email, password string) (name, address, hash string, err error) {
	name, address = strings.TrimSpace(username), util.NormalizeEmail(email)
	if err := util.ValidateUsername(name); err != nil {
		return "", "", "", err
	}
	if util.IsGuestName(name) {
		return "", "", "", errUsernameTaken
	}
	if err := util.ValidateEmail(address); err != nil {
		return "", "", "", err
	}
	if err := util.ValidatePassword(password); err != nil {
		return "", "", "", err
	}
	if hash, err = HashPassword(password); err != nil {
		return "", "", "", fmt.Errorf("%w: hash password: %w", errCreateUser, err)
	}
	return name, address, hash, nil
}

var errUsernameTaken = apperr.New(apperr.UsernameTaken, "that username is already taken — choose another")

// saveUserError tells the user that the name or the email is taken; any other error is one of the server.
func saveUserError(err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		if pqErr.Constraint == "users_email_key" {
			return apperr.New(apperr.EmailTaken, "that email is already in use — sign in or use another")
		}
		return errUsernameTaken
	}
	return fmt.Errorf("%w: save user: %w", errCreateUser, err)
}

// scanUserFromRow scans a user from a database row, handling nullable email field.
func scanUserFromRow(row *sql.Row) (*User, error) {
	user := &User{}
	var email sql.NullString
	var ratings []byte

	err := row.Scan(
		&user.ID,
		&user.Username,
		&email,
		&user.PasswordHash,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.Guest,
		&ratings,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("scan user from row: %w", errUserNotFound)
	}
	if err != nil {
		return nil, fmt.Errorf("scan user from row: %w", err)
	}

	if ratings != nil {
		if err := json.Unmarshal(ratings, &user.Ratings); err != nil {
			return nil, fmt.Errorf("scan user from row: ratings: %w", err)
		}
	}

	// Handle nullable email
	if email.Valid {
		user.Email = &email.String
	}

	return user, nil
}

// GetUserByUsername retrieves a user from the database by username.
// Returns the User or an error if the user is not found or database operation fails.
func (a *Accounts) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()

	query := selectUserFields + ` WHERE username = $1`
	row := a.conn.QueryRowContext(ctx, query, username)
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
func (a *Accounts) GetUserByID(ctx context.Context, userID string) (*User, error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()

	query := selectUserFields + ` WHERE id = $1`
	row := a.conn.QueryRowContext(ctx, query, userID)
	user, err := scanUserFromRow(row)
	if err != nil {
		return nil, fmt.Errorf("get user by ID (userID=%s): %w", userID, err)
	}
	return user, nil
}

var errUserNotFound = apperr.New(apperr.AccountNotFound, "user not found")

// errCreateUser marks a server error in CreateUser; its other errors are meant for the user.
var errCreateUser = errors.New("could not create account")

// ErrInvalidCredentials does not tell whether the username or the password is wrong.
var ErrInvalidCredentials = errors.New("invalid credentials")

// AuthenticateUser verifies user credentials and returns the user if authentication succeeds.
// Returns an error with generic message "invalid credentials" if authentication fails
// (to prevent username enumeration attacks).
// The user is not taken from the cache: the password may have just been changed.
func (a *Accounts) AuthenticateUser(ctx context.Context, username, password string) (*User, error) {
	user, err := a.GetUserByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		if !errors.Is(err, errUserNotFound) {
			return nil, fmt.Errorf("authenticate user: %w", err)
		}
		CheckPasswordHash(password, dummyHash())
		return nil, ErrInvalidCredentials
	}

	if user.Guest { // as if there were no such user, also in the response time
		CheckPasswordHash(password, dummyHash())
		return nil, ErrInvalidCredentials
	}
	if !CheckPasswordHash(password, user.PasswordHash) {
		return nil, ErrInvalidCredentials
	}
	a.upgradePasswordHash(ctx, user, password)

	return user, nil
}

// upgradePasswordHash replaces a hash made with a lower cost. A failure does not prevent the login.
func (a *Accounts) upgradePasswordHash(ctx context.Context, user *User, password string) {
	if cost, err := bcrypt.Cost([]byte(user.PasswordHash)); err != nil || cost >= bcryptCost {
		return
	}
	hash, err := HashPassword(password)
	if err == nil {
		ctx, cancel := a.db.WithTimeout(ctx)
		defer cancel()
		// The old hash in the condition protects a password that was changed in the meantime.
		_, err = a.conn.ExecContext(ctx, `UPDATE users SET password_hash = $1 WHERE id = $2 AND password_hash = $3`, hash, user.ID, user.PasswordHash)
	}
	if err != nil {
		util.LogErrorContext(ctx, "Could not upgrade the password hash", err, "user_id", user.ID)
		return
	}
	user.PasswordHash = hash
	a.InvalidateUserCache(user.ID)
}

// GetUserIDFromPlayerID retrieves the user_id associated with a player_id.
// This is used to link game players to user accounts for statistics tracking.
// Returns the user_id or an error if the player has no associated user.
func (a *Accounts) GetUserIDFromPlayerID(ctx context.Context, playerID string) (string, error) {
	ctx, cancel := a.db.WithTimeout(ctx)
	defer cancel()

	var userID sql.NullString
	err := a.conn.QueryRowContext(ctx, `SELECT user_id FROM players WHERE id = $1`, playerID).Scan(&userID)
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
