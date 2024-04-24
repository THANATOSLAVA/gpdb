package autofill

import (
	"context"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
)

type Handler interface {
	// handle will process the config and update the config
	handle(context.Context, *common.Config, *jobconfig.JobConfig) (*jobconfig.JobConfig, error)
	// ableToHandle returns true if this handler is able to handle current config
	ableToHandle(*jobconfig.JobConfig) bool
}

var _handlers []Handler

func Process(ctx context.Context, serverConfig *common.Config, jobConfig *jobconfig.JobConfig) (*jobconfig.JobConfig, error) {
	var err error
	for _, handler := range _handlers {
		if handler.ableToHandle(jobConfig) {
			if jobConfig, err = handler.handle(ctx, serverConfig, jobConfig); err != nil {
				return nil, err
			}
		}
	}
	return jobConfig, nil
}
