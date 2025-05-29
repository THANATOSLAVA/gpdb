package hub

import (
	"context"
	"fmt"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
)

// -------------------------------- ExportTasks RPC -----------------------------------------------------------//
// Exports the current task configuration in yaml format,
// since the configuration is received in yaml format as part of task configuration.
func (s *Server) ExportTasks(ctx context.Context, in *idl.ExportTasksRequest) (*idl.ExportTasksReply, error) {
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return nil, err
	}

	taskYamlConfigStr, err := utils.System.ReadFile(taskConfigFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read task configuration file %w", err)
	}

	return &idl.ExportTasksReply{TaskConfigInYaml: string(taskYamlConfigStr)}, nil
}
