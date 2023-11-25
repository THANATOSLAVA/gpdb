package controller

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"

	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	errSessionIDNotExists         = errors.New("sessionID not exists")
	timeoutSessionCleanerInterval = time.Second
)

type defaultManager struct {
	sessions map[string]*Session
	nextID   int64
	lock     sync.Mutex
}

func generateID(s *defaultManager, _ string) string {
	s.nextID++
	return fmt.Sprintf("%v", s.nextID)
}

func (s *defaultManager) NewSession(dbname, username, password, host string, port int, timeout int32, sslConfig *common.SSLConfig) (*Session, error) {
	s.lock.Lock()
	defer s.lock.Unlock()

	id := generateID(s, "")

	if _, exist := s.sessions[id]; exist {
		return nil, fmt.Errorf("Session already exist: %s", id)
	}

	gpss.Glogger.Infof("session:%s initializing...", id)
	dsn := db.NewDataSourceName(dbname, username, password, host, port, id)
	if sslConfig != nil {
		gpss.Glogger.Infof("session:%s custom ssl config for db connection", id)
		dsn.CustomSSLCerts(sslConfig.CertFile, sslConfig.KeyFile, sslConfig.CAFile)
	}

	gpss.Glogger.Infof("session:%s open db connection", id)
	conn, err := db.OpenDBConnForDataAPI(context.Background(), dsn)
	if err != nil {
		gpss.Glogger.Errorf("session:%s open db connection error: %v", id, err)
		return nil, err
	}
	gpss.Glogger.Infof("session:%s create db extension gpss and dataflow", id)
	if err := conn.CreateExtensions(); err != nil {
		gpss.Glogger.Errorf("session:%s create db extension dataflow error: %v", id, err)
		return nil, err
	}

	task := NewTask()
	task.SetDBConn(conn)
	now := time.Now()
	session := Session{ID: id, conn: conn, task: task, TimeoutInSeconds: timeout, CreatedTime: now, LastActiveTime: now}

	s.sessions[id] = &session
	gpss.Glogger.Infof("session:%s initialized, timeout:%d", id, timeout)
	return &session, nil
}

// DelSession delete session by sessionID
func (s *defaultManager) DelSession(sessionID string) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	session, ok := s.sessions[sessionID]
	if !ok {
		gpss.Glogger.Infof("session:%s does not exist", sessionID)
		return errSessionIDNotExists
	}
	gpss.Glogger.Infof("delete session:%s, reason: active delete", sessionID)
	delete(s.sessions, sessionID)
	if err := session.conn.Close(); err != nil {
		gpss.Glogger.Errorf("error release gp connection of session:%s, err:%v", sessionID, err)
	} else {
		gpss.Glogger.Infof("release gp connection of session:%s success", sessionID)
	}
	return nil
}

func (s *defaultManager) GetSession(sessionID string) (session *Session, ok bool) {
	s.lock.Lock()
	defer s.lock.Unlock()
	session, ok = s.sessions[sessionID]
	if ok {
		session.LastActiveTime = time.Now()
	}
	return
}

func (s *defaultManager) startTimeoutSessionCleaner() {
	gpss.Glogger.Infof("start timeout session cleaner...")
	go func() {
		for {
			s.cleanTimeoutSessions()
			time.Sleep(timeoutSessionCleanerInterval)
		}
	}()
}

func (s *defaultManager) cleanTimeoutSessions() {
	s.lock.Lock()
	defer s.lock.Unlock()
	now := time.Now()
	for sessionId, session := range s.sessions {
		// timeout==0 means never timeout
		if session.TimeoutInSeconds == 0 {
			continue
		}
		if now.Sub(session.LastActiveTime).Milliseconds() > int64(session.TimeoutInSeconds)*1000 {
			gpss.Glogger.Infof("delete session:%s, reason:session timeout, created time:%v, last active time:%v, timeout:%d seconds",
				sessionId, session.CreatedTime, session.LastActiveTime, session.TimeoutInSeconds)
			delete(s.sessions, sessionId)
			go func(session *Session) {
				session.task.AbortQuery()
				if err := session.task.Close(); err != nil {
					gpss.Glogger.Errorf("error close task in timeout session cleaner, session:%v, err:%v", session, err)
				}
				if err := session.conn.Close(); err != nil {
					gpss.Glogger.Errorf("error release gp connection of session in timeout session cleaner, session:%v, err:%v", session, err)
				} else {
					gpss.Glogger.Infof("release gp connection of session:%s success", session.ID)
				}
			}(session)
		}
	}
}

func NewSessionManager() SessionManager {
	m := &defaultManager{sessions: map[string]*Session{}}
	m.startTimeoutSessionCleaner()
	return m
}
