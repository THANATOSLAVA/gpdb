package kafkaload

type HistoryStore interface {
	LoadHistory() interface{}
	SaveHistory(string, string)
	ProcessMetadata(interface{})
	Init(interface{})
	Reset()
}
