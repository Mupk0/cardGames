package ws

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/apperr"
	"github.com/Mupk0/cardGames/internal/message"
	"github.com/Mupk0/cardGames/internal/store/storetest"
)

func TestGuestsCannotWatch(t *testing.T) {
	repo := storetest.NewMemory()
	srv, url := startServer(t, testConfig, repo)
	_, state := startGame(t, url, repo)
	id := repo.AddGuest()
	guest := dial(t, url, id)
	refused := func(msg string) {
		t.Helper()
		send(t, guest, msg)
		_ = guest.SetReadDeadline(time.Now().Add(3 * time.Second))
		for {
			_, raw, err := guest.ReadMessage()
			if err != nil {
				t.Fatalf("%s: %v", msg, err)
			}
			var answer struct{ Type, Code string }
			_ = json.Unmarshal(raw, &answer)
			if answer.Type == "games" || answer.Type == "watch_state" || answer.Type == "error" && answer.Code != apperr.AccountRequired {
				t.Fatalf("%s: %s", msg, raw)
			}
			if answer.Type == "error" {
				return
			}
		}
	}
	refused(`{"type":"list_games"}`)
	refused(`{"type":"watch_game","game_id":"` + state.GameID + `"}`)

	// And over HTTP they have no history
	for player, want := range map[string]string{id: apperr.AccountRequired, repo.AddUser(1500): ""} {
		token, err := testJWT.GenerateToken(player, "test", 1)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/api/games", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		got := ""
		if _, err := srv.AuthenticateRegistered(r); err != nil {
			got = apperr.From(err).Code
		}
		if got != want {
			t.Errorf("code = %q, want %q", got, want)
		}
	}
}

func TestProfileAndTableOfAGuest(t *testing.T) {
	repo := storetest.NewMemory()
	_, url := startServer(t, testConfig, repo)
	id := repo.AddGuest()
	guest := dial(t, url, id)
	send(t, guest, `{"type":"get_user_info"}`)
	_ = guest.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		var info message.UserInfo
		if err := guest.ReadJSON(&info); err != nil {
			t.Fatal(err)
		}
		if info.Type == message.TypeUserInfo {
			if !info.Data.Guest {
				t.Errorf("info = %+v", info.Data)
			}
			break
		}
	}

	send(t, guest, `{"type":"accept_bot","kind":"durak"}`)
	for _, p := range nextGame(t, guest).Players {
		if p.Rating != 0 {
			t.Errorf("a rating without rated games: %+v", p)
		}
	}
}
