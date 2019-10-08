package kafkaload

type Progress interface {
	RecordProgressForBatch(start, end string, insertedRows int64) error
	ReadProgress() interface{}
	EndProgress()
	Report()
}

func NewProgressImpl(hs HistoryStore, engine LoadEngine) Progress {
	return NewKafkaProgress(hs, engine)
}
