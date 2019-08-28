package kafkaload

type Progress interface {
	RecordProgressForBatch(start, end string, insertedRows int64)
	ReadProgress() interface{}
	EndProgress()
	Report()
}

func NewProgressImpl(hs HistoryStore, engine *ExternalTableEngine) Progress {

	return NewKafkaProgress(hs, engine)
}
