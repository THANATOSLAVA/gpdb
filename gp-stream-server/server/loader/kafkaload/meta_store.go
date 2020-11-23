package kafkaload

type HistoryStore interface {
	LoadHistory() (interface{}, error)
	SaveHistory(string, string) error
	ProcessMetadata(interface{})
	Init(interface{})
	Reset()
}
