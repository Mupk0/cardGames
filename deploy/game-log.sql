-- A game move by move, with the position after every action. Run it with psql -v game=ID
SELECT
    e.seq,
    to_char(e.created_at, 'HH24:MI:SS.MS') AS time,
    COALESCE(u.username, e.player_id) AS player,
    e.action,
    e.details,
    (SELECT string_agg(COALESCE(pu.username, p->>'id') || ': '
        || COALESCE((SELECT string_agg(card, ' ') FROM jsonb_array_elements_text(p->'hand') AS card), '-'), E'\n')
     FROM jsonb_array_elements(e.position->'players') AS p LEFT JOIN users pu ON pu.id = p->>'id') AS hands,
    CASE g.kind
        WHEN 'durak' THEN concat_ws(E'\n',
            e.position->>'phase',
            'trump: ' || (e.position->>'trump_card'),
            'table: ' || (SELECT string_agg(attack || '/' || COALESCE(NULLIF(defence, ''), '?'), ' ')
                FROM jsonb_each_text(e.position->'table_cards') AS t(attack, defence)))
        WHEN 'twenty_one' THEN concat_ws(E'\n',
            'deal ' || (e.position->>'deal'),
            (SELECT string_agg(COALESCE(pu.username, p->>'id') || ' has won ' || (p->>'won')
                || CASE WHEN (p->>'stopped')::boolean THEN ', stopped' ELSE '' END, E'\n')
             FROM jsonb_array_elements(e.position->'players') AS p LEFT JOIN users pu ON pu.id = p->>'id'),
            'last deal: ' || (SELECT string_agg(COALESCE(du.username, h.id) || ' '
                    || (SELECT string_agg(card, ' ') FROM jsonb_array_elements_text(h.hand) AS card), ', ')
                FROM jsonb_each(e.position->'last_deal'->'hands') AS h(id, hand) LEFT JOIN users du ON du.id = h.id))
        WHEN 'uno' THEN concat_ws(E'\n',
            'top: ' || (e.position->'played'->>-1),
            'color: ' || (e.position->>'color'),
            'drawn: ' || (e.position->>'drawn'))
        WHEN 'poker' THEN concat_ws(E'\n',
            'hand ' || (e.position->>'number'),
            'board: ' || (SELECT string_agg(card, ' ') FROM jsonb_array_elements_text(e.position->'board') AS card),
            'pot: ' || COALESCE(e.position->>'pot', '0'),
            (SELECT string_agg(COALESCE(pu.username, p->>'id') || ' has ' || (p->>'stack')
                || COALESCE(', bets ' || (p->>'bet'), ''), E'\n')
             FROM jsonb_array_elements(e.position->'players') AS p LEFT JOIN users pu ON pu.id = p->>'id'),
            'last hands: ' || (SELECT string_agg(concat_ws(' ', '#' || (h->>'number'), 'pot ' || (h->>'pot'),
                    COALESCE('to ' || COALESCE(wu.username, h->>'winner_id'), 'divided')), ', ')
                FROM jsonb_array_elements(e.position->'last_hands') AS h LEFT JOIN users wu ON wu.id = h->>'winner_id'))
    END AS state,
    COALESCE(jsonb_array_length(e.position->'deck'), 0) AS deck
FROM game_events e
JOIN games g ON g.id = e.game_id
LEFT JOIN users u ON u.id = e.player_id
WHERE e.game_id = :'game'
ORDER BY e.seq;
