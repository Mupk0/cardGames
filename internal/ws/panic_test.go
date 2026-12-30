package ws

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mupk0/cardGames/internal/auth"
	"github.com/Mupk0/cardGames/internal/store/storetest"
	"github.com/gorilla/websocket"
)

type panickingRepo struct {
	*storetest.Memory
	broken atomic.Bool
}

func (r *panickingRepo) User(ctx context.Context, userID string) (*auth.User, error) {
	if r.broken.Load() {
		panic("bug in User")
	}
	return r.Memory.User(ctx, userID)
}

func TestPanicClosesOnlyOneConnection(t *testing.T) {
	repo := &panickingRepo{Memory: storetest.NewMemory()}
	srv, url := startServer(t, testConfig, repo)
	alice, bob := repo.AddUser(1500), repo.AddUser(1500)
	a, b := dial(t, url, alice), dial(t, url, bob)
	isUserInfo := func(m lobbyMessage) bool { return m.Type == "user_info" }

	repo.broken.Store(true)
	send(t, a, `{"type":"get_user_info"}`)
	_ = a.SetReadDeadline(time.Now().Add(3 * time.Second))
	for {
		if _, _, err := a.ReadMessage(); err != nil {
			if !websocket.IsCloseError(err, websocket.CloseInternalServerErr) {
				t.Errorf("closed with %v, want code 1011", err)
			}
			break
		}
	}
	repo.broken.Store(false)

	send(t, b, `{"type":"get_user_info"}`)
	readUntil(t, b, "a reply to the other player", isUserInfo)
	for deadline := time.Now().Add(3 * time.Second); srv.hub.IsConnected(alice); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the broken connection is still registered")
		}
	}
	a = dial(t, url, alice)
	send(t, a, `{"type":"get_user_info"}`)
	readUntil(t, a, "a reply after reconnecting", isUserInfo)
}
