// Package db provides context-aware database operations with timeouts.
package db

import (
	"context"
	"database/sql"
	"time"
)

// DefaultQueryTimeout is the default timeout for database queries.
// This can be overridden per-query using context.
var DefaultQueryTimeout time.Duration

// InitQueryTimeout initializes the default query timeout from config.
func InitQueryTimeout(timeout time.Duration) {
	DefaultQueryTimeout = timeout
}

// WithTimeout creates a context with the default query timeout.
// If timeout is 0, uses a default of 10 seconds.
func WithTimeout() (context.Context, context.CancelFunc) {
	timeout := DefaultQueryTimeout
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	return context.WithTimeout(context.Background(), timeout)
}

// WithCustomTimeout creates a context with a custom timeout.
func WithCustomTimeout(duration time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), duration)
}

// ExecContext executes a query with context and timeout.
func ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	return Conn.ExecContext(ctx, query, args...)
}

// QueryContext executes a query that returns rows with context and timeout.
func QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	return Conn.QueryContext(ctx, query, args...)
}

// QueryRowContext executes a query that returns a single row with context and timeout.
func QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	return Conn.QueryRowContext(ctx, query, args...)
}

// BeginTx starts a transaction with context and timeout.
func BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	return Conn.BeginTx(ctx, opts)
}

