-- Without the column these would become invites to Durak
DELETE FROM invites WHERE kind <> 'durak';
ALTER TABLE invites DROP COLUMN kind;
ALTER TABLE lobby DROP COLUMN kind;
