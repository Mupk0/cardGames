package ws

import (
	"sync"
	"testing"
)

func TestGameLock(t *testing.T) {
	const gameID = "unit-lock"
	var wg sync.WaitGroup
	counter := 0 // the race detector reports an error if the lock does not work
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer lockGame(gameID)()
			counter++
		}()
	}
	wg.Wait()
	if counter != 50 {
		t.Errorf("counter = %d, want 50", counter)
	}

	unlock := lockGame(gameID)
	if _, ok := tryLockGame(gameID); ok {
		t.Error("a busy game was locked")
	}
	unlockOther, ok := tryLockGame("unit-lock-other")
	if !ok {
		t.Fatal("games must not block each other")
	}
	unlockOther()
	unlock()
	if unlock, ok = tryLockGame(gameID); !ok {
		t.Fatal("the released game is still locked")
	}
	unlock()

	gameLocks.Lock()
	defer gameLocks.Unlock()
	if n := len(gameLocks.locks); n != 0 {
		t.Errorf("%d unused locks are kept in memory", n)
	}
}
