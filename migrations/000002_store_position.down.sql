-- Stop the server first, see the up migration.
UPDATE games SET
    attacker_id = CASE WHEN finished THEN '' ELSE position->>'attacker_id' END,
    defender_id = CASE WHEN finished THEN '' ELSE position->>'defender_id' END,
    phase = CASE WHEN finished THEN 'finished' ELSE position->>'phase' END,
    current_round = (position->>'round')::integer,
    trump_card = position->>'trump_card',
    deck = COALESCE(position->'deck', '[]'),
    pending_attacks = CASE WHEN finished THEN '[]' ELSE COALESCE(position->'pending_attacks', '[]') END,
    discarded_cards = COALESCE(position->'discarded_cards', '[]'),
    table_cards = COALESCE(position->'table_cards', '{}'),
    last_defend_attack = position->>'last_attack',
    last_defend_card = position->>'last_defence'
WHERE position IS NOT NULL;

UPDATE game_players gp SET hand = COALESCE(p.player->'hand', '[]')
FROM games g CROSS JOIN LATERAL jsonb_array_elements(g.position->'players') AS p(player)
WHERE g.id = gp.game_id AND g.position IS NOT NULL AND p.player->>'id' = gp.player_id;

ALTER TABLE games
    ALTER COLUMN attacker_id SET NOT NULL,
    ALTER COLUMN defender_id SET NOT NULL,
    ALTER COLUMN trump_card SET NOT NULL,
    DROP COLUMN position,
    DROP COLUMN kind;
