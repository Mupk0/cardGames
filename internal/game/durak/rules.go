package durak

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/game/cards"
)

// MinHandSize is the number of cards dealt at the start, and up to which hands are refilled after a turn.
const MinHandSize = 6

// MaxAttackCards is the number of cards that may attack in one round, however many the defender has.
const MaxAttackCards = 6

// Player is a participant with the cards in their hand.
type Player struct {
	ID   string   `json:"id"`
	Hand []string `json:"hand,omitempty"`
}

// State is everything the rules of Durak depend on. Its methods are the moves: they need neither a
// database nor a connection. A rejected move returns an *apperr.Error and changes nothing.
//
// It is stored as JSON. Fields may be added, but the present names must stay: games in progress have them.
type State struct {
	Players    []Player          `json:"players"` // in the order of their turns
	AttackerID string            `json:"attacker_id"`
	DefenderID string            `json:"defender_id"`
	Phase      GamePhase         `json:"phase"`
	Round      int               `json:"round"`
	TrumpCard  string            `json:"trump_card"`
	Deck       []string          `json:"deck,omitempty"`            // dealt from the beginning; the trump card is the last one
	Pending    []string          `json:"pending_attacks,omitempty"` // selected by the attacker; they stay in hand until EndTurn
	Table      map[string]string `json:"table_cards,omitempty"`     // attack card -> card that beats it, "" if not beaten yet
	// Order has the attacking cards of Table, or of LastTable if the table is empty, as they were put there. Use
	// AttackOrder: games that began before this field do not have all of them.
	Order     []string `json:"table_order,omitempty"`
	Discarded []string `json:"discarded_cards,omitempty"`
	// Defence is what the defender is going to beat with: attack card -> their card. The cards stay in hand until
	// EndTurn, and nobody else may know about them.
	Defence map[string]string `json:"pending_defence,omitempty"`

	// The pair of cards that beat the last of the attack, shown to the players
	LastAttack  string `json:"last_attack,omitempty"`
	LastDefence string `json:"last_defence,omitempty"`
	// LastTable has all the pairs if a defence has ended the round at once: nobody has seen them on the table
	LastTable map[string]string `json:"last_table,omitempty"`
}

// hand returns the player's cards, or nil if there is no such player.
func (s *State) hand(playerID string) *[]string {
	i := slices.IndexFunc(s.Players, func(p Player) bool { return p.ID == playerID })
	if i < 0 {
		return nil
	}
	return &s.Players[i].Hand
}

// removeCard returns the hand without the card. The original slice is not changed.
func removeCard(hand []string, card string) []string {
	i := slices.Index(hand, card)
	if i < 0 {
		return hand
	}
	return slices.Delete(slices.Clone(hand), i, i+1)
}

// CurrentPlayerID returns whose move it is.
func (s *State) CurrentPlayerID() string {
	switch s.Phase {
	case PhaseAttack:
		return s.AttackerID
	case PhaseDefend, PhasePickup:
		return s.DefenderID
	default:
		return ""
	}
}

// PlayCard selects a card for the attack, beats attackCard with it or, while the opponent is defending,
// throws it in at once. turnOver is true if the round is over and the defender attacks next.
func (s *State) PlayCard(playerID, card, attackCard string) (turnOver bool, err error) {
	hand := s.hand(playerID)
	if hand == nil {
		return false, apperr.New(apperr.NoActiveGame, "Player not found in game")
	}
	if !slices.Contains(*hand, card) {
		return false, apperr.With(apperr.CardNotInHand, apperr.Params{"card": card}, fmt.Sprintf("You don't have card %s", card))
	}
	switch {
	case s.Phase == PhaseAttack:
		return false, s.selectCard(playerID, card)
	case playerID == s.AttackerID && (s.Phase == PhaseDefend || s.Phase == PhasePickup):
		return false, s.throwIn(card)
	case s.Phase == PhaseDefend:
		return s.beat(playerID, card, attackCard)
	case s.Phase == PhasePickup:
		return false, apperr.New(apperr.MustPickUp, "Defender must pick up cards first")
	default:
		return false, apperr.New(apperr.WrongPhase, "Invalid game phase")
	}
}

// selectCard adds a card to the attack: the first one, or one thrown in after the defence.
func (s *State) selectCard(playerID, card string) error {
	if playerID != s.AttackerID {
		return apperr.New(apperr.NotYourAttack, "Not your turn to attack")
	}
	if slices.Contains(s.Pending, card) {
		return apperr.New(apperr.CardAlreadySelected, "Card already selected")
	}
	if err := s.checkAttackCard(card); err != nil {
		return err
	}
	s.Pending = append(slices.Clone(s.Pending), card)
	return nil
}

// throwIn adds a card to the attack while the defender is beating it.
func (s *State) throwIn(card string) error {
	if err := s.checkAttackCard(card); err != nil {
		return err
	}
	hand := s.hand(s.AttackerID)
	*hand = removeCard(*hand, card)
	s.Table = maps.Clone(s.Table)
	s.putAttack(card)
	s.startDefence()
	return nil
}

func (s *State) putAttack(card string) {
	s.Table[card] = ""
	s.Order = append(slices.Clone(s.Order), card)
}

// AttackOrder returns the attacking cards of Table, or of LastTable if the table is empty, in the order in which they
// were put there.
func (s *State) AttackOrder() []string {
	table := s.Table
	if len(table) == 0 {
		table = s.LastTable
	}
	order := make([]string, 0, len(table))
	for _, card := range slices.Sorted(maps.Keys(table)) {
		if !slices.Contains(s.Order, card) { // it was there before the server began to remember the order
			order = append(order, card)
		}
	}
	for _, card := range s.Order {
		if _, onTable := table[card]; onTable {
			order = append(order, card)
		}
	}
	return order
}

// checkAttackCard reports why the card cannot join the attack. Its rank must be among the cards of the
// round, both attacking and beating ones, and the defender must have a card for every one to be beaten.
func (s *State) checkAttackCard(card string) error {
	ranks, unbeaten := slices.Clone(s.Pending), len(s.Pending)
	for attackCard, defence := range s.Table {
		ranks = append(ranks, attackCard, defence)
		if defence == "" {
			unbeaten++
		}
	}
	sameRank := func(c string) bool { return cards.Rank(c) == cards.Rank(card) }
	if len(ranks) > 0 && !slices.ContainsFunc(ranks, sameRank) {
		return apperr.New(apperr.CardRankMismatch, "You can only select cards with the same value (rank) as the cards on the table")
	}
	if len(s.Table)+len(s.Pending) >= MaxAttackCards {
		return apperr.With(apperr.AttackFull, apperr.Params{"count": MaxAttackCards},
			fmt.Sprintf("You cannot attack with more than %d cards in a round", MaxAttackCards))
	}
	if defence := s.hand(s.DefenderID); defence != nil && unbeaten+1 > len(*defence) {
		return apperr.With(apperr.TooManyCards, apperr.Params{"count": len(*defence)},
			fmt.Sprintf("You cannot attack with more cards than the defender has (%d cards)", len(*defence)))
	}
	return nil
}

// UnselectCard takes a selected card back from the attack or from the defence.
func (s *State) UnselectCard(playerID, card string) error {
	if playerID == s.DefenderID && s.Phase == PhaseDefend {
		if !s.dropFromDefence(card) {
			return apperr.New(apperr.CardNotSelected, "Card is not selected")
		}
		return nil
	}
	if s.Phase != PhaseAttack {
		return apperr.New(apperr.WrongPhase, "You can only take a card back during attack phase")
	}
	if playerID != s.AttackerID {
		return apperr.New(apperr.NotYourAttack, "Not your turn to attack")
	}
	if !slices.Contains(s.Pending, card) {
		return apperr.New(apperr.CardNotSelected, "Card is not selected")
	}
	s.Pending = removeCard(s.Pending, card)
	return nil
}

// dropFromDefence reports whether the card was selected for the defence.
func (s *State) dropFromDefence(card string) bool {
	before := len(s.Defence)
	s.Defence = maps.Clone(s.Defence)
	maps.DeleteFunc(s.Defence, func(_, defence string) bool { return defence == card })
	return len(s.Defence) < before
}

// SelectDefence chooses a card to beat attackCard with. Until EndTurn the defender may change their mind: the
// card leaves the place that it had before, and takes the place of the one chosen for attackCard.
func (s *State) SelectDefence(playerID, card, attackCard string) error {
	switch s.Phase {
	case PhaseDefend:
	case PhasePickup:
		return apperr.New(apperr.MustPickUp, "Defender must pick up cards first")
	default:
		return apperr.New(apperr.WrongPhase, "You can only defend during defend phase")
	}
	if err := s.checkDefence(playerID, card, attackCard); err != nil {
		return err
	}
	if !slices.Contains(*s.hand(playerID), card) {
		return apperr.With(apperr.CardNotInHand, apperr.Params{"card": card}, fmt.Sprintf("You don't have card %s", card))
	}
	s.dropFromDefence(card)
	if s.Defence == nil {
		s.Defence = make(map[string]string)
	}
	s.Defence[attackCard] = card
	return nil
}

// defenceReady reports whether a card is chosen for everything that is not beaten yet.
func (s *State) defenceReady() bool {
	for attackCard, defence := range s.Table {
		if defence == "" && s.Defence[attackCard] == "" {
			return false
		}
	}
	return len(s.Defence) > 0
}

// endDefence beats the attack with the chosen cards.
func (s *State) endDefence() error {
	if !s.defenceReady() {
		// The attacker may have thrown a card in at the last moment
		return apperr.New(apperr.NotAllBeaten, "Beat all the cards first, or pick them up")
	}
	table, order := maps.Clone(s.Table), s.AttackOrder()
	chosen := s.Defence
	for _, attackCard := range slices.Sorted(maps.Keys(chosen)) {
		table[attackCard] = chosen[attackCard]
		turnOver, err := s.beat(s.DefenderID, chosen[attackCard], attackCard)
		if err != nil {
			return err
		}
		if turnOver {
			s.LastTable, s.Order = table, order
		}
	}
	return nil
}

// checkDefence reports why the player cannot beat attackCard with the card.
func (s *State) checkDefence(playerID, card, attackCard string) error {
	if playerID != s.DefenderID {
		return apperr.New(apperr.NotYourDefence, "Not your turn to defend")
	}
	if attackCard == "" {
		return apperr.New(apperr.AttackCardRequired, "You must specify which attack card to beat")
	}
	defence, onTable := s.Table[attackCard]
	if !onTable {
		return apperr.New(apperr.AttackCardInvalid, "Invalid attack card")
	}
	if defence != "" {
		return apperr.New(apperr.CardAlreadyBeaten, "This attack card is already defended")
	}
	if !CanBeat(attackCard, card, cards.Suit(s.TrumpCard)) {
		return apperr.With(apperr.CardCannotBeat, apperr.Params{"card": card, "attack_card": attackCard},
			fmt.Sprintf("Card %s cannot beat %s", card, attackCard))
	}
	return nil
}

// beat puts the card on the table at once.
func (s *State) beat(playerID, card, attackCard string) (turnOver bool, err error) {
	if err := s.checkDefence(playerID, card, attackCard); err != nil {
		return false, err
	}

	s.dropFromDefence(card)
	delete(s.Defence, attackCard)
	hand := s.hand(playerID)
	*hand = removeCard(*hand, card)
	s.Table[attackCard] = card
	for _, d := range s.Table {
		if d == "" {
			return false, nil
		}
	}

	// The attacker may throw in more, unless everybody can see that nothing can be added
	s.LastAttack, s.LastDefence = attackCard, card
	s.Phase = PhaseAttack
	if len(*hand) == 0 || len(*s.hand(s.AttackerID)) == 0 || len(s.Table) >= MaxAttackCards {
		s.finishRound()
		return true, nil
	}
	return false, nil
}

// finishRound discards the beaten cards and makes the defender the next attacker.
func (s *State) finishRound() {
	s.Discarded = append(slices.Clone(s.Discarded), s.takeTable()...)
	attacker := s.AttackerID
	if i := slices.IndexFunc(s.Players, func(p Player) bool { return p.ID == s.DefenderID }); i >= 0 {
		s.AttackerID = s.DefenderID
		s.DefenderID = s.Players[(i+1)%len(s.Players)].ID
	}
	s.startRound(attacker)
}

// EndTurn puts the selected cards on the table. The defender then has to beat them, or to pick them up
// if none can be beaten. If nothing is selected after a defence, the round is over. For the defender it beats the
// attack with the cards from SelectDefence.
func (s *State) EndTurn(playerID string) error {
	if playerID == s.DefenderID && s.Phase == PhaseDefend {
		return s.endDefence()
	}
	if playerID != s.AttackerID {
		return apperr.New(apperr.NotYourAttack, "Not your turn to end")
	}
	if s.Phase != PhaseAttack {
		return apperr.New(apperr.WrongPhase, "You can only end turn during attack phase")
	}
	if len(s.Pending) == 0 {
		if len(s.Table) == 0 {
			return apperr.New(apperr.NoCardsSelected, "No cards selected to attack with")
		}
		s.finishRound()
		return nil
	}
	hand := s.hand(playerID)
	if hand == nil {
		return apperr.New(apperr.NoActiveGame, "Player not found in game")
	}

	if len(s.Table) == 0 {
		s.Table, s.Order = make(map[string]string, len(s.Pending)), nil
	}
	for _, card := range s.Pending {
		if slices.Contains(*hand, card) {
			*hand = removeCard(*hand, card)
			s.putAttack(card)
		}
	}
	s.Pending = nil
	s.startDefence()
	return nil
}

// startDefence lets the defender beat the cards on the table, or only pick them up if that is impossible.
func (s *State) startDefence() {
	s.Phase = PhasePickup
	if s.defenderCanBeat() {
		s.Phase = PhaseDefend
	}
}

// defenderCanBeat reports whether the defender can beat at least one of the unbeaten cards on the table.
func (s *State) defenderCanBeat() bool {
	hand := s.hand(s.DefenderID)
	if hand == nil {
		return false
	}
	trump := cards.Suit(s.TrumpCard)
	for attackCard, defence := range s.Table {
		if defence == "" && slices.ContainsFunc(*hand, func(card string) bool { return CanBeat(attackCard, card, trump) }) {
			return true
		}
	}
	return false
}

// Pickup gives all cards on the table to the defender. The same player attacks again.
func (s *State) Pickup(playerID string) error {
	if playerID != s.DefenderID {
		return apperr.New(apperr.NotDefender, "Only defender can pick up cards")
	}
	if s.Phase != PhaseDefend && s.Phase != PhasePickup {
		return apperr.New(apperr.WrongPhase, "Cannot pick up - not in defend or pickup phase")
	}
	if len(s.Table) == 0 {
		return apperr.New(apperr.NoCardsOnTable, "No cards to pick up")
	}
	hand := s.hand(playerID)
	if hand == nil {
		return apperr.New(apperr.NoActiveGame, "Player not found in game")
	}
	*hand = append(slices.Clone(*hand), s.takeTable()...)
	s.LastAttack, s.LastDefence = "", ""
	s.startRound(s.AttackerID)
	return nil
}

// AttackOnTimeout attacks for a player who has run out of time: with the cards they have selected, or else
// with the lowest one. An attack cannot be skipped, but nobody has to throw in after a defence.
func (s *State) AttackOnTimeout() error {
	if s.Phase != PhaseAttack {
		return apperr.New(apperr.WrongPhase, "Only an attack can be played on timeout")
	}
	if hand := s.hand(s.AttackerID); len(s.Pending) == 0 && len(s.Table) == 0 && hand != nil && len(*hand) > 0 {
		s.Pending = []string{lowestCard(*hand, cards.Suit(s.TrumpCard))}
	}
	return s.EndTurn(s.AttackerID)
}

// DefendOnTimeout moves for a defender who has run out of time: beats the attack if they have chosen cards for all
// of it, or else picks it up. It returns the cards that were played.
func (s *State) DefendOnTimeout() (played []string, err error) {
	if s.Phase == PhaseDefend && s.defenceReady() {
		played = slices.Sorted(maps.Values(s.Defence))
		return played, s.endDefence()
	}
	return nil, s.Pickup(s.DefenderID)
}

// lowestCard returns the card of the lowest rank; trumps are higher than all other cards.
func lowestCard(hand []string, trumpSuit string) string {
	return slices.MinFunc(hand, func(a, b string) int {
		if aTrump, bTrump := IsTrump(a, trumpSuit), IsTrump(b, trumpSuit); aTrump != bTrump {
			if aTrump {
				return 1
			}
			return -1
		}
		return RankOrder[cards.Rank(a)] - RankOrder[cards.Rank(b)]
	})
}

// Result reports whether the game is over: at most one player has cards left. That player has lost;
// loserID is empty in a draw. While the defender can still beat the last attack, or there are cards to
// draw after it, the game goes on.
func (s *State) Result() (loserID string, over bool) {
	if s.Phase == PhaseDefend || len(s.Deck) > 0 {
		return "", false
	}
	for _, p := range s.Players {
		if len(p.Hand) == 0 {
			continue
		}
		if loserID != "" {
			return "", false
		}
		loserID = p.ID
	}
	return loserID, true
}

// takeTable clears the table and returns its cards in a fixed order.
func (s *State) takeTable() []string {
	cards := make([]string, 0, 2*len(s.Table))
	for _, attackCard := range slices.Sorted(maps.Keys(s.Table)) {
		cards = append(cards, attackCard)
		if defence := s.Table[attackCard]; defence != "" {
			cards = append(cards, defence)
		}
	}
	s.Table = nil
	return cards
}

// startRound begins the next round. lastAttacker is who attacked in the previous one.
func (s *State) startRound(lastAttacker string) {
	s.Phase = PhaseAttack
	s.Round++
	s.Pending, s.Defence, s.LastTable, s.Order = nil, nil, nil, nil
	s.deal(lastAttacker)
}

// deal refills the hands from the deck: first the hand of the given player, then the others in turn.
// The order decides who gets the last cards and the trump card.
func (s *State) deal(firstID string) {
	first := max(0, slices.IndexFunc(s.Players, func(p Player) bool { return p.ID == firstID }))
	for i := range s.Players {
		hand := &s.Players[(first+i)%len(s.Players)].Hand
		n := min(MinHandSize-len(*hand), len(s.Deck))
		if n > 0 {
			*hand = append(slices.Clone(*hand), s.Deck[:n]...)
			s.Deck = s.Deck[n:]
		}
	}
}

// firstAttacker returns who begins the game: the player with the lowest trump, or the first player if
// nobody has one.
func firstAttacker(players []Player, trumpCard string) string {
	first, lowest := "", ""
	for _, p := range players {
		if first == "" {
			first = p.ID
		}
		for _, card := range p.Hand {
			if IsTrump(card, cards.Suit(trumpCard)) && (lowest == "" || CanBeat(card, lowest, cards.Suit(trumpCard))) {
				first, lowest = p.ID, card
			}
		}
	}
	return first
}
