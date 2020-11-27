package kafkaload

type HistoryStore interface {
	LoadHistory() (map[int32]int64, error)
	SaveHistory(string, string) error
	ProcessMetadata(interface{})
	Init(map[int32]int64)
	Reset()
}
