package controller

import (
	"errors"
	"fmt"
	"sync"

	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	errSessionIDNotExists = errors.New("sessionID not exists")
)

// SessionManager is a singleton instance to manage gpss sessions.
type SessionManager interface {
	NewSession(peerAddr, dbname, username, password, host string, port int) (*Session, error)
	DelSession(sessionID string) error
	GetSession(sessionID string) (*Session, bool)
	DeleteSessionByAddr(peerAddr string) error
}

type defaultManager struct {
	sessions map[string]*Session
	// map peerAddr to sessionID array
	sessionIDs map[string][]string
	nextID     int64
	lock       sync.Mutex
}

var GlobalSessionManager = &defaultManager{
	sessions:   map[string]*Session{},
	sessionIDs: make(map[string][]string),
}

func generateID(s *defaultManager, _ string) string {
	s.nextID++
	return fmt.Sprintf("%v", s.nextID)
}

func (s *defaultManager) NewSession(peerAddr, dbname, username, password, host string, port int) (*Session, error) {
	s.lock.Lock()
	defer s.lock.Unlock()

	id := generateID(s, "")

	if _, exist := s.sessions[id]; exist {
		return nil, fmt.Errorf("Session already exist: %s", id)
	}
	conn, err := db.OpenDBConnForDataAPI(dbname, username, password, host, port)
	if err != nil {
		return nil, err
	}
	err = conn.CreateExtension("gpss")
	if err != nil {
		return nil, err
	}

	task := NewTask()
	task.SetDBConn(conn)
	session := Session{ID: id, conn: conn, task: task}

	if peerAddr != "" {
		s.sessionIDs[peerAddr] = append(s.sessionIDs[peerAddr], session.ID)
	}

	s.sessions[id] = &session
	return &session, nil
}

// DelSession delete session by sessionID
func (s *defaultManager) DelSession(sessionID string) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok {
		return errSessionIDNotExists
	}
	delete(s.sessions, sessionID)
	session.conn.Close() // DelSession succeed even if the conn.Close() failed, so ignore the err return
	return nil
}

func (s *defaultManager) GetSession(sessionID string) (sess *Session, ok bool) {
	s.lock.Lock()
	defer s.lock.Unlock()
	sess, ok = s.sessions[sessionID]
	return
}

// DeleteSessionByAddr close and delete sessions by peer address
func (s *defaultManager) DeleteSessionByAddr(peerAddr string) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	if ids, found := s.sessionIDs[peerAddr]; found {
		for _, sessionID := range ids {
			if sess, ok := s.sessions[sessionID]; ok {
				// TODO: use gplog API
				fmt.Printf("force close session %s\n", sessionID)
				sess.task.AbortQuery()
				// ignore the error return here
				sess.task.Close()
				sess.conn.Close()
				delete(s.sessions, sessionID)
			}
		}
		delete(s.sessionIDs, peerAddr)
	}
	return nil
}
