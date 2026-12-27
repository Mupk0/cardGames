-- A game of Durak move by move, with the position after every action. Run it with psql -v game=ID
SELECT
    e.seq,
    to_char(e.created_at, 'HH24:MI:SS.MS') AS time,
    COALESCE(u.username, e.player_id) AS player,
    e.action,
    e.details,
    e.position->>'phase' AS phase,
    (SELECT string_agg(COALESCE(pu.username, p->>'id') || ': '
        || COALESCE((SELECT string_agg(card, ' ') FROM jsonb_array_elements_text(p->'hand') AS card), '-'), E'\n')
     FROM jsonb_array_elements(e.position->'players') AS p LEFT JOIN users pu ON pu.id = p->>'id') AS hands,
    (SELECT string_agg(attack || '/' || COALESCE(NULLIF(defence, ''), '?'), ' ')
     FROM jsonb_each_text(e.position->'table_cards') AS t(attack, defence)) AS on_table,
    e.position->>'trump_card' AS trump,
    COALESCE(jsonb_array_length(e.position->'deck'), 0) AS deck
FROM game_events e
LEFT JOIN users u ON u.id = e.player_id
WHERE e.game_id = :'game'
ORDER BY e.seq;
