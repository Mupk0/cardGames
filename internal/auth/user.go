package auth

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID           string
	Username     string
	Email        *string
	PasswordHash string
	Wins         int
	Losses       int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}

func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

func CreateUser(db *sql.DB, username, email, password string) (*User, error) {
	// Validate input
	if username == "" {
		return nil, fmt.Errorf("username is required")
	}
	if password == "" {
		return nil, fmt.Errorf("password is required")
	}
	if len(password) < 6 {
		return nil, fmt.Errorf("password must be at least 6 characters")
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

	err = db.QueryRow(query, userID, username, emailPtr, passwordHash).Scan(&user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return user, nil
}

func GetUserByUsername(db *sql.DB, username string) (*User, error) {
	user := &User{}
	var email sql.NullString

	query := `SELECT id, username, email, password_hash, wins, losses, created_at, updated_at FROM users WHERE username = $1`
	err := db.QueryRow(query, username).Scan(
		&user.ID,
		&user.Username,
		&email,
		&user.PasswordHash,
		&user.Wins,
		&user.Losses,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err == sql.ErrNoRows {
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

func GetUserByID(db *sql.DB, userID string) (*User, error) {
	user := &User{}
	var email sql.NullString

	query := `SELECT id, username, email, password_hash, wins, losses, created_at, updated_at FROM users WHERE id = $1`
	err := db.QueryRow(query, userID).Scan(
		&user.ID,
		&user.Username,
		&email,
		&user.PasswordHash,
		&user.Wins,
		&user.Losses,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err == sql.ErrNoRows {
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

func AuthenticateUser(db *sql.DB, username, password string) (*User, error) {
	user, err := GetUserByUsername(db, username)
	if err != nil {
		return nil, fmt.Errorf("invalid credentials")
	}

	if !CheckPasswordHash(password, user.PasswordHash) {
		return nil, fmt.Errorf("invalid credentials")
	}

	return user, nil
}

// IncrementWin increments the win counter for a user
func IncrementWin(db *sql.DB, userID string) error {
	_, err := db.Exec(`
		UPDATE users 
		SET wins = wins + 1, updated_at = now()
		WHERE id = $1
	`, userID)
	return err
}

// IncrementLoss increments the loss counter for a user
func IncrementLoss(db *sql.DB, userID string) error {
	_, err := db.Exec(`
		UPDATE users 
		SET losses = losses + 1, updated_at = now()
		WHERE id = $1
	`, userID)
	return err
}

// GetUserIDFromPlayerID gets the user_id for a given player_id
func GetUserIDFromPlayerID(db *sql.DB, playerID string) (string, error) {
	var userID sql.NullString
	err := db.QueryRow(`SELECT user_id FROM players WHERE id = $1`, playerID).Scan(&userID)
	if err != nil {
		return "", err
	}
	if !userID.Valid {
		return "", fmt.Errorf("player %s has no associated user", playerID)
	}
	return userID.String, nil
}
