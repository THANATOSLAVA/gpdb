package rabbitmqload

import (
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

// Factory is used to create interfaces which are used to new jobs.
type Factory interface {
	CreateFormatContainer() (format.Container, error)
	CreateExtChannel(config parse.RabbitMQConfig) (gpss.ExternalTableChannelService, error)
	CreateFlow() (flow.ValveFlow, error)
}
