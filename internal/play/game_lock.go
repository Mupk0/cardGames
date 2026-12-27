package play

import "sync"

type gameLock struct {
	sync.Mutex
	users int // holders and waiters; the entry is deleted when it drops to zero
}

// lockGame makes actions of one game run strictly one after another. The lock must be taken before
// the game is loaded and held until the result is saved and sent, so that every action sees the
// previous one and players receive states in the right order. It is not reentrant.
func (s *Service) lockGame(gameID string) (unlock func()) {
	l := s.acquireGameLock(gameID)
	l.Lock()
	return func() {
		l.Unlock()
		s.releaseGameLock(gameID, l)
	}
}

// tryLockGame is lockGame that gives up at once if another action is in progress.
func (s *Service) tryLockGame(gameID string) (unlock func(), ok bool) {
	l := s.acquireGameLock(gameID)
	if !l.TryLock() {
		s.releaseGameLock(gameID, l)
		return nil, false
	}
	return func() {
		l.Unlock()
		s.releaseGameLock(gameID, l)
	}, true
}

func (s *Service) acquireGameLock(gameID string) *gameLock {
	s.locks.Lock()
	defer s.locks.Unlock()
	l := s.locks.byID[gameID]
	if l == nil {
		l = &gameLock{}
		s.locks.byID[gameID] = l
	}
	l.users++
	return l
}

func (s *Service) releaseGameLock(gameID string, l *gameLock) {
	s.locks.Lock()
	defer s.locks.Unlock()
	l.users--
	if l.users == 0 {
		delete(s.locks.byID, gameID)
	}
}
