package controller

import (
	"fmt"
	"sync"

	"github.com/greenplum-db/gpss/utils/db"
)

const (
	dBTYPE = "postgres"
)

// SessionManager is a singleton instance to manage gpss sessions.
type SessionManager interface {
	NewSession(username, password, host string, port int) (string, error)
	DelSession(sessionID string) error
	GetSession(sessionID string) (*Session, bool)
	RegisterChannel(key string, c <-chan [][]byte) error
	GetChannel(key string) (<-chan [][]byte, bool)
}

type defaultManager struct {
	sessions map[string]*Session
	nextID   int64
	lock     sync.Mutex
	channels map[string]<-chan [][]byte
}

var manager = defaultManager{
	sessions: map[string]*Session{},
	channels: map[string]<-chan [][]byte{},
}

var overrideManager SessionManager

// GetSessionManager returns the singleton SessionManager instance.
func GetSessionManager() SessionManager {
	if overrideManager != nil {
		return overrideManager
	}
	return &manager
}

func generateID(s *defaultManager, _ string) string {
	s.nextID++
	return fmt.Sprintf("%v", s.nextID)
}

func (s *defaultManager) NewSession(dbname, username, host string, port int) (string, error) {
	s.lock.Lock()
	defer s.lock.Unlock()

	id := generateID(s, "")

	if _, exist := s.sessions[id]; exist {
		return "", fmt.Errorf("Session already exist: %s", id)
	}

	conn, err := db.OpenDBConn(dbname, username, host, port)
	if err != nil {
		return "", err
	}
	session := Session{conn: conn}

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
	//close(session.StatusChannel)
	session.conn.Close()
	delete(s.sessions, sessionID)
	return nil
}

func (s *defaultManager) GetSession(sessionID string) (sess *Session, ok bool) {
	s.lock.Lock()
	defer s.lock.Unlock()
	sess, ok = s.sessions[sessionID]
	return
}

func (s *defaultManager) RegisterChannel(key string, c <-chan [][]byte) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.channels[key] = c
	return nil
}

func (s *defaultManager) GetChannel(key string) (<-chan [][]byte, bool) {
	s.lock.Lock()
	defer s.lock.Unlock()
	c, ok := s.channels[key]
	return c, ok
}
