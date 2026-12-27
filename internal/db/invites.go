package db

import (
	"context"
	"fmt"
	"time"
)

// Invite is a game with a friend who opens a link.
type Invite struct {
	Code      string
	HostID    string
	GuestID   string // empty until somebody opens the link
	Kind      string // which game they will play
	ExpiresAt time.Time
}

// ListInvites returns the invites that have not expired.
func (d *DB) ListInvites(ctx context.Context) ([]Invite, error) {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	rows, err := d.conn.QueryContext(ctx, `SELECT code, host_id, COALESCE(guest_id, ''), kind, expires_at FROM invites WHERE expires_at > now()`)
	if err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	defer rows.Close()
	var invites []Invite
	for rows.Next() {
		var in Invite
		if err := rows.Scan(&in.Code, &in.HostID, &in.GuestID, &in.Kind, &in.ExpiresAt); err != nil {
			return nil, fmt.Errorf("list invites: %w", err)
		}
		invites = append(invites, in)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	return invites, nil
}

// SaveInvite adds an invite or changes its guest. It replaces an older invite of the host.
func (d *DB) SaveInvite(ctx context.Context, in Invite) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	_, err := d.conn.ExecContext(ctx, `
		INSERT INTO invites (code, host_id, guest_id, kind, expires_at) VALUES ($1, $2, NULLIF($3, ''), $4, $5)
		ON CONFLICT (host_id) DO UPDATE SET
			code = EXCLUDED.code, guest_id = EXCLUDED.guest_id, kind = EXCLUDED.kind, expires_at = EXCLUDED.expires_at`,
		in.Code, in.HostID, in.GuestID, in.Kind, in.ExpiresAt.UTC())
	if err != nil {
		return fmt.Errorf("save invite: %w", err)
	}
	return nil
}

// DeleteInvite does nothing if there is no such invite.
func (d *DB) DeleteInvite(ctx context.Context, code string) error {
	ctx, cancel := d.WithTimeout(ctx)
	defer cancel()
	if _, err := d.conn.ExecContext(ctx, `DELETE FROM invites WHERE code = $1`, code); err != nil {
		return fmt.Errorf("delete invite: %w", err)
	}
	return nil
}
