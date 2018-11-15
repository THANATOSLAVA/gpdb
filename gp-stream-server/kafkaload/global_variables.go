package kafkaload

var (
	ErrCode       int
	ReceiveSigInt bool
	DebugPort     int
)

const KeywordIgnored = "__IGNORED__"
const gpkafkaPrefix = "gpkafkaload"
