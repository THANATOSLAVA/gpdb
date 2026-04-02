package agent

import (
	"context"
	"fmt"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/postgres"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
)

// UpdatePgHbaConfAndReload is agent RPC implementation which updates the segment pg_hba.conf
// with the given address list and then reloads the segment with pg_ctl reload.
// When req.Remove is true, it removes replication entries matching req.Addrs instead of adding them.
func (s *Server) UpdatePgHbaConfAndReload(ctx context.Context, req *idl.UpdatePgHbaConfRequest) (*idl.UpdatePgHbaConfResponse, error) {
	var err error
	if req.Remove {
		err = postgres.RemoveSegmentPgHbaConf(req.Pgdata)
	} else {
		err = postgres.UpdateSegmentPgHbaConf(req.Pgdata, req.Addrs, req.Replication)
	}
	if err != nil {
		return &idl.UpdatePgHbaConfResponse{}, fmt.Errorf("updating pg_hba.conf: %w", err)
	}

	pgCtlReloadCmd := &postgres.PgCtlReload{
		PgData: req.Pgdata,
	}
	out, err := utils.RunGpCommandContext(ctx, pgCtlReloadCmd, s.GpHome)
	if err != nil {
		return &idl.UpdatePgHbaConfResponse{}, fmt.Errorf("executing pg_ctl reload: %s, %w", out, err)
	}

	return &idl.UpdatePgHbaConfResponse{}, nil
}
