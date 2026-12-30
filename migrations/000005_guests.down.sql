-- Without the column guests would be matched with registered players
DELETE FROM users WHERE is_guest;
DROP INDEX idx_users_guests;
ALTER TABLE users DROP COLUMN is_guest;
