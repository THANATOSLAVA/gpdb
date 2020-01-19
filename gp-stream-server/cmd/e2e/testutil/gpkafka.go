package testutil

import "context"

const (
	// GpkafkaProgramForTest is the gpkafka binary name which used in end to end tests
	GpkafkaProgramForTest = "../../../gpkafka"
)

// gpkafka subcmd name
const (
	gpkafkaSubcmdLoad    = cliSubcmdLoad
	gpkafkaSubcmdHistory = cliSubcmdHistory
)

// RunGpkafkaHistory execute the gpkafka history command
func RunGpkafkaHistory(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpkafkaProgramForTest, gpkafkaSubcmdHistory, flags.Strings())
}
