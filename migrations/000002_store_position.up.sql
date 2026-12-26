-- The position of a game becomes one value that only the rules of its kind understand. Stop the server first:
-- a move that it saves in the old columns after this would be lost.
ALTER TABLE games
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'durak',
    -- Empty in games that had ended before this column was added
    ADD COLUMN position JSONB;

UPDATE games g SET position = jsonb_strip_nulls(jsonb_build_object(
    'players', (
        SELECT jsonb_agg(jsonb_build_object('id', gp.player_id, 'hand', gp.hand) ORDER BY gp.player_id COLLATE "C")
        FROM game_players gp WHERE gp.game_id = g.id),
    'attacker_id', g.attacker_id,
    'defender_id', g.defender_id,
    'phase', g.phase,
    'round', g.current_round,
    'trump_card', g.trump_card,
    'deck', g.deck,
    'pending_attacks', g.pending_attacks,
    'table_cards', g.table_cards,
    'discarded_cards', g.discarded_cards,
    'last_attack', g.last_defend_attack,
    'last_defence', g.last_defend_card))
WHERE NOT g.finished;

-- The old columns, and game_players.hand, are not used any more. They stay for the down migration.
ALTER TABLE games
    ALTER COLUMN attacker_id DROP NOT NULL,
    ALTER COLUMN defender_id DROP NOT NULL,
    ALTER COLUMN trump_card DROP NOT NULL;
