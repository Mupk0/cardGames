package ws

import "sync"

// gameLocks holds one mutex per game that is being used right now.
var gameLocks = struct {
	sync.Mutex
	locks map[string]*gameLock
}{locks: make(map[string]*gameLock)}

type gameLock struct {
	sync.Mutex
	users int // holders and waiters; the entry is deleted when it drops to zero
}

// lockGame makes actions of one game run strictly one after another. The lock must be taken before
// the game is loaded and held until the result is saved and sent, so that every action sees the
// previous one and players receive states in the right order. It is not reentrant.
func lockGame(gameID string) (unlock func()) {
	l := acquireGameLock(gameID)
	l.Lock()
	return func() {
		l.Unlock()
		releaseGameLock(gameID, l)
	}
}

// tryLockGame is lockGame that gives up at once if another action is in progress.
func tryLockGame(gameID string) (unlock func(), ok bool) {
	l := acquireGameLock(gameID)
	if !l.TryLock() {
		releaseGameLock(gameID, l)
		return nil, false
	}
	return func() {
		l.Unlock()
		releaseGameLock(gameID, l)
	}, true
}

func acquireGameLock(gameID string) *gameLock {
	gameLocks.Lock()
	defer gameLocks.Unlock()
	l := gameLocks.locks[gameID]
	if l == nil {
		l = &gameLock{}
		gameLocks.locks[gameID] = l
	}
	l.users++
	return l
}

func releaseGameLock(gameID string, l *gameLock) {
	gameLocks.Lock()
	defer gameLocks.Unlock()
	l.users--
	if l.users == 0 {
		delete(gameLocks.locks, gameID)
	}
}
