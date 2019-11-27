package kafkaload

type Progress interface {
	RecordProgressForBatch(start, end string, insertedRows int64) error
	ReadProgress() *BatchProgress
	EndProgress()
	Report()
}
