package controller

import (
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
)

const (
	dBTYPE = "postgres"
)

// SessionManager is a singleton instance to manage gpss sessions.
type SessionManager interface {
	NewSession(option string) (string, error)
	DelSession(sessionID string) error
	GetSession(sessionID string) (*Session, bool)
	RegisterChannel(key string, c <-chan []byte) error
	GetChannel(key string) (<-chan []byte, bool)
}

// Session manages a database connection.
type Session struct {
	ID string
	DB *sql.DB

	// StatusChannel is used to report error during INSERT query execution.
	// If any error avaiable then any operation of the same session must
	// stop and report error. A nil indicates the query is finished successfully.
	StatusChannel chan error

	// DataChannel is used to transfer binary data between write() and gpfdist server.
	DataChannel chan []byte

	busy   int32
	status error
}

func (s *Session) prepare() bool {
	return atomic.CompareAndSwapInt32(&s.busy, 0, 1)
}

func (s *Session) finish() {
	atomic.StoreInt32(&s.busy, 0)
}

type defaultManager struct {
	sessions map[string]*Session
	nextID   int64
	lock     sync.Mutex
	channels map[string]<-chan []byte
}

var manager = defaultManager{
	sessions: map[string]*Session{},
	channels: map[string]<-chan []byte{},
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
	session.DataChannel = make(chan []byte)
	session.StatusChannel = make(chan error)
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
	close(session.StatusChannel)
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

func (s *defaultManager) RegisterChannel(key string, c <-chan []byte) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.channels[key] = c
	return nil
}

func (s *defaultManager) GetChannel(key string) (<-chan []byte, bool) {
	s.lock.Lock()
	defer s.lock.Unlock()
	c, ok := s.channels[key]
	return c, ok
}
