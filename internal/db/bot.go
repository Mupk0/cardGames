package db

// BotID is the player that the server moves for. It has a row in players but no account: nobody can sign in as
// the bot, and it has no rating. It plays many games at once, so never look for "the game of the bot".
const BotID = "00000000-0000-4000-8000-000000000b07"
