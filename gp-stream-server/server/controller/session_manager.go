package controller

import (
	"fmt"
	"sync"

	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

const (
	dBTYPE = "postgres"
)

// SessionManager is a singleton instance to manage gpss sessions.
type SessionManager interface {
	NewSession(username, password, host string, port int) (string, error)
	DelSession(sessionID string) error
	GetSession(sessionID string) (*Session, bool)
	flow.FlowManager
}

type defaultManager struct {
	sessions map[string]*Session
	nextID   int64
	lock     sync.Mutex
	flows    map[string]*flow.ChannelFlow
}

var GlobalSessionManager = &defaultManager{
	sessions: map[string]*Session{},
	flows:    map[string]*flow.ChannelFlow{},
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

	task := NewTask()
	session := Session{conn: conn, task: task}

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

func (s *defaultManager) RegisterFlow(f flow.Flow, key string) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.flows[key] = f.(*flow.ChannelFlow)
	return nil
}

func (s *defaultManager) GetFlow(key string) flow.Flow {
	s.lock.Lock()
	defer s.lock.Unlock()
	c, ok := s.flows[key]
	if ok {
		return c
	}
	return nil
}
