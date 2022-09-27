package controller

import (
	"errors"
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"sync"

	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	errSessionIDNotExists = errors.New("sessionID not exists")
)

type defaultManager struct {
	sessions map[string]*Session
	nextID   int64
	lock     sync.Mutex
}

var globalSessionManager = &defaultManager{
	sessions: map[string]*Session{},
}

func generateID(s *defaultManager, _ string) string {
	s.nextID++
	return fmt.Sprintf("%v", s.nextID)
}

func (s *defaultManager) NewSession(dbname, username, password, host string, port int, sslConfig *common.SSLConfig) (*Session, error) {
	s.lock.Lock()
	defer s.lock.Unlock()

	id := generateID(s, "")

	if _, exist := s.sessions[id]; exist {
		return nil, fmt.Errorf("Session already exist: %s", id)
	}

	gpss.Glogger.Infof("session:%s initializing...", id)
	dsn := db.NewDataSourceName(dbname, username, password, host, port)
	if sslConfig != nil {
		gpss.Glogger.Infof("session:%s custom ssl config for db connection", id)
		dsn.CustomSSLCerts(sslConfig.CertFile, sslConfig.KeyFile, sslConfig.CAFile)
	}

	gpss.Glogger.Infof("session:%s open db connection", id)
	conn, err := db.OpenDBConnForDataAPI(dsn)
	if err != nil {
		gpss.Glogger.Errorf("session:%s open db connection error: %v", id, err)
		return nil, err
	}
	gpss.Glogger.Infof("session:%s open db connection success", id)

	gpss.Glogger.Infof("session:%s create db extension gpss", id)
	err = conn.CreateExtension("gpss")
	if err != nil {
		gpss.Glogger.Errorf("session:%s create db extension gpss error: %v", id, err)
		return nil, err
	}
	gpss.Glogger.Infof("session:%s create db extension dataflow", id)
	err = conn.CreateExtension("dataflow")
	if err != nil {
		gpss.Glogger.Errorf("session:%s create db extension dataflow error: %v", id, err)
		return nil, err
	}

	task := NewTask()
	task.SetDBConn(conn)
	session := Session{ID: id, conn: conn, task: task}

	s.sessions[id] = &session
	gpss.Glogger.Infof("session:%s initialized", id)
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
