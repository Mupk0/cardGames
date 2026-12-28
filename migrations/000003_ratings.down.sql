-- Only the rating of Durak has a place in the old columns
UPDATE users u SET rating = r.rating, wins = r.wins, losses = r.losses
FROM ratings r WHERE r.user_id = u.id AND r.kind = 'durak';
DROP TABLE ratings;
