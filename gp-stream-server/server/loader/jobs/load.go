package jobs

import (
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
)

func EstimateLoad(job gpss.Job) (int, error) {
	switch j := job.(type) {
	case *kafkaload.KafkaJob:
		return j.EstimateLoad()
	case *common.ForeignSourceGreenplumTargetJob:
		return j.EstimateLoad()
	default:
		return 1, nil
	}
}
