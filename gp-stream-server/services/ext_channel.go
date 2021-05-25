package services

import (
	"context"
	"fmt"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
)

const (
	extensionGpss = "gpss"
)

// ExtChannel is the implementation of External Table Channel
type ExtChannel struct {
	dbconn db.GPDBConnection
}

// NewExtChannel returns a new ExtChannel
func NewExtChannel(dbconn db.GPDBConnection) (echan *ExtChannel, err error) {
	if err = dbconn.CreateExtension(extensionGpss); nil != err {
		return
	}
	return &ExtChannel{
		dbconn: dbconn,
	}, nil
}

// CreateExternalTable creates an external table
func (echan *ExtChannel) CreateExternalTable(ctx context.Context, r gpss.ExtChannelRequest) (err error) {
	// drop if external table exists?
	sql := getDropExtTableSQL(r)
	_, err = echan.dbconn.Exec(sql)
	if nil != err {
		return
	}
	sql = getCreateExtTableSQL(r)
	_, err = echan.dbconn.Exec(sql)
	return err
}

// InsertFromExternalTable exec insert from external table
func (echan *ExtChannel) InsertFromExternalTable(ctx context.Context, r gpss.ExtChannelRequest) (err error) {
	sql := getInsertSQL(r)
	_, err = echan.dbconn.Exec(sql)
	return err
}

func getDropExtTableSQL(r gpss.ExtChannelRequest) string {
	return fmt.Sprintf("drop external table if exists %s", r.ExtTable)
}

func getCreateExtTableSQL(r gpss.ExtChannelRequest) string {
	return fmt.Sprintf("create external table %s (like %s) location('%s') format '%s'", r.ExtTable, r.TargetTable, r.Location, r.Format)
}

func getInsertSQL(r gpss.ExtChannelRequest) string {
	return fmt.Sprintf("insert into %s select * from %s", r.TargetTable, r.ExtTable)
}

// Clean all resources.
func (echan *ExtChannel) Clean() {
	echan.dbconn.Close()
}
