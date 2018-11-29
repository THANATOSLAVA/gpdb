package kafkaload

var (
	ErrCode       int
	ReceiveSigInt bool
	DebugPort     int
)

const KeywordIgnored = "__IGNORED__"
const gpkafkaPrefix = "gpkafkaload"
const PGTimestampFormat = "2006-01-02 15:04:05.999-07"
