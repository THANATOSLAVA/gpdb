package controller

import (
	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

// SessionManager is a singleton instance to manage gpss sessions.
type SessionManager interface {
	NewSession(dbname, username, password, host string, port int, timeout int32, sslConfig *common.SSLConfig) (*Session, error)
	DelSession(sessionID string) error
	GetSession(sessionID string) (*Session, bool)
}

// CheckRequestHelper is a wrapper for helper methods to check dataapi rpc requests.
// This can be mocked in unit tests.
type CheckRequestHelper interface {
	CheckConnectRequest(*api.ConnectRequest) error
	CheckOpenRequest(*api.OpenRequest) error
	CheckWriteRequest(*api.WriteRequest) error
	CheckCloseRequest(*api.CloseRequest) error
	CheckListTableRequest(*api.ListTableRequest) error
	CheckListSchemaRequest(*api.ListSchemaRequest) error
	CheckDescribeTableRequest(*api.DescribeTableRequest) error
}

// ServerHelper is a wrapper for various gpss server function.
// Created for easier mock. Could be removed after refactoring engine interface.
type ServerHelper interface {
	AsyncExec(task *LoadTask)
}
