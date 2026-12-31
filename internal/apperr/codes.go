package apperr

// Codes of errors. The web client has a text for every code in web/src/locales ("serverError.<code>").
// Clients rely on the codes, so do not rename them.
const (
	// Any request
	InvalidRequest   = "invalid_request"
	MethodNotAllowed = "method_not_allowed"
	RateLimited      = "rate_limited"
	ServerError      = "server_error"

	// Accounts and sessions
	AccountNotFound    = "account_not_found"
	AccountRequired    = "account_required"
	AlreadyRegistered  = "already_registered"
	EmailInvalid       = "email_invalid"
	EmailRequired      = "email_required"
	EmailTaken         = "email_taken"
	EmailUnavailable   = "email_unavailable"
	InvalidCredentials = "invalid_credentials"
	TooManyLogins      = "too_many_logins" // minutes
	PasswordRequired   = "password_required"
	PasswordTooLong    = "password_too_long"  // max
	PasswordTooShort   = "password_too_short" // min
	ResetLinkInvalid   = "reset_link_invalid"
	SessionExpired     = "session_expired"
	SessionReplaced    = "session_replaced"
	UsernameInvalid    = "username_invalid"
	UsernameRequired   = "username_required"
	UsernameTaken      = "username_taken"
	UsernameTooLong    = "username_too_long"  // max
	UsernameTooShort   = "username_too_short" // min

	// Finding a game
	AlreadyInGame      = "already_in_game"
	BotUnavailable     = "bot_unavailable"
	GameFinished       = "game_finished"
	GameNotFound       = "game_not_found"
	InviteNotFound     = "invite_not_found"
	InviteTaken        = "invite_taken"
	NoActiveGame       = "no_active_game"
	RematchUnavailable = "rematch_unavailable"
	SearchFailed       = "search_failed"

	// Moves
	AlreadyDrawn        = "already_drawn"
	AttackCardInvalid   = "attack_card_invalid"
	AttackCardRequired  = "attack_card_required"
	CannotCheck         = "cannot_check"
	CannotRaise         = "cannot_raise"
	CardAlreadyBeaten   = "card_already_beaten"
	CardAlreadySelected = "card_already_selected"
	CardCannotBeat      = "card_cannot_beat" // card, attack_card
	CardNotInHand       = "card_not_in_hand" // card
	CardNotPlayable     = "card_not_playable"
	CardNotSelected     = "card_not_selected"
	CardRankMismatch    = "card_rank_mismatch"
	ColorRequired       = "color_required"
	DrawFirst           = "draw_first"
	HandComplete        = "hand_complete"
	MustPickUp          = "must_pick_up"
	NotAllBeaten        = "not_all_beaten"
	NoCardsOnTable      = "no_cards_on_table"
	NoCardsSelected     = "no_cards_selected"
	NotDefender         = "not_defender"
	NotYourAttack       = "not_your_attack"
	NotYourDefence      = "not_your_defence"
	NotYourTurn         = "not_your_turn"
	NothingToCall       = "nothing_to_call"
	OnlyDrawnCard       = "only_drawn_card"
	AttackFull          = "attack_full"     // count
	RaiseTooLarge       = "raise_too_large" // max
	RaiseTooSmall       = "raise_too_small" // min
	TooManyCards        = "too_many_cards"  // count
	WildFourNotAllowed  = "wild_four_not_allowed"
	WrongGame           = "wrong_game"
	WrongPhase          = "wrong_phase"
)
