-- Remove unused rounds table
-- This table was created in init.sql but is never used in the codebase.
-- The SaveRound() function was removed, and no code references this table.

DROP TABLE IF EXISTS rounds CASCADE;

