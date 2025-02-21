package hub

import (
	"context"
	"fmt"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"

	"path/filepath"
)

// -------------------------------- ExportTasks RPC -----------------------------------------------------------//
// Exports the current task configuration in yaml format,
// since the configuration is received in yaml format as part of task configuration.
func (s *Server) ExportTasks(ctx context.Context, in *idl.ExportTasksRequest) (*idl.ExportTasksReply, error) {
	taskYamlConfigStr, err := utils.System.ReadFile(filepath.Join(s.GpHome, constants.TaskConfigFileName))
	if err != nil {
		return nil, fmt.Errorf("failed to read task configuration file %w", err)
	}

	return &idl.ExportTasksReply{TaskConfigInYaml: string(taskYamlConfigStr)}, nil
}
