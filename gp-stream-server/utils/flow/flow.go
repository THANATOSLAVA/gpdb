package flow

type Flow interface {
	Put([][]byte) int64
	Get() [][]byte
	Open()
	Close()
}
