package controller

import (
	"database/sql"
	"fmt"
	"sync"

	_ "github.com/lib/pq"
)

const (
	dBTYPE = "postgres"
)

// SessionManager is a singleton instance to manage gpss sessions.
type SessionManager interface {
	NewSession(option string) (string, error)
	DelSession(sessionID string) error
	GetSession(sessionID string) (*Session, bool)
}

// Session manages a database connection.
type Session struct {
	ID string
	DB *sql.DB
}

type defaultManager struct {
	sessions map[string]*Session
	nextID   int64
	lock     sync.Mutex
}

var manager = defaultManager{
	sessions: map[string]*Session{},
}

// GetSessionManager returns the singleton SessionManager instance.
func GetSessionManager() SessionManager {
	return &manager
}

func generateID(s *defaultManager, opt string) string {
	s.nextID++
	return fmt.Sprintf("%v", s.nextID)
}

func (s *defaultManager) NewSession(option string) (string, error) {
	s.lock.Lock()
	defer s.lock.Unlock()

	id := generateID(s, option)

	if _, exist := s.sessions[id]; exist {
		return "", fmt.Errorf("Session already exist: %s", option)
	}

	db, err := sql.Open(dBTYPE, option)
	if err != nil {
		return "", err
	}

	if err = db.Ping(); err != nil {
		return "", err
	}

	session := Session{DB: db}
	s.sessions[id] = &session
	return id, nil
}

func (s *defaultManager) DelSession(sessionID string) error {
	s.lock.Lock()
	defer s.lock.Unlock()

	session, ok := s.sessions[sessionID]
	if !ok {
		return fmt.Errorf("sessionID not exists")
	}
	session.DB.Close()
	delete(s.sessions, sessionID)
	return nil
}

func (s *defaultManager) GetSession(sessionID string) (sess *Session, ok bool) {
	s.lock.Lock()
	defer s.lock.Unlock()
	sess, ok = s.sessions[sessionID]
	return
}
