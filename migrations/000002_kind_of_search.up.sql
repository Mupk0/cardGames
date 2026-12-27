-- With the default, the previous version of the server works after this migration too
ALTER TABLE lobby
    -- The game that a ready player looks for; for the others it means nothing
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'durak';

ALTER TABLE invites
    -- The game that starts when the friend comes
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'durak';
