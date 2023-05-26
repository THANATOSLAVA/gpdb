package common

import (
	"context"
	"errors"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var errConnectionIsNil = errors.New("static connection factory error, connection is nil")

var _ ConnectionFactory = (*DefaultConnectionFactory)(nil)
var _ ConnectionFactory = (*StaticConnectionFactory)(nil)

// ConnectionFactory is a factory to create database connection
// It's more convenient to mock compared to db.OpenDBConn
type ConnectionFactory interface {
	NewConnection(ctx context.Context, dsn *db.DataSourceName) (db.GPDBConnection, error)
}

// DefaultConnectionFactory is a wrapper for method db.OpenDBConn
type DefaultConnectionFactory struct{}

func (factory *DefaultConnectionFactory) NewConnection(ctx context.Context, dsn *db.DataSourceName) (db.GPDBConnection, error) {
	return db.OpenDBConn(ctx, dsn)
}

// StaticConnectionFactory doesn't create a connection
// It just returns the static connection passed to it when NewStaticConnectionFactory
// It's mainly used for tests
type StaticConnectionFactory struct {
	connection db.GPDBConnection
}

func (factory *StaticConnectionFactory) NewConnection(_ context.Context, _ *db.DataSourceName) (db.GPDBConnection, error) {
	if factory.connection == nil {
		return nil, errConnectionIsNil
	}
	return factory.connection, nil
}

func NewStaticConnectionFactory(connection db.GPDBConnection) *StaticConnectionFactory {
	return &StaticConnectionFactory{
		connection: connection,
	}
}
