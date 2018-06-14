package flow

type Flow interface {
	Put([][]byte) int64
	Get() [][]byte
}

type FlowManager interface {
	RegisterFlow(flow Flow, key string) error
	GetFlow(key string) Flow
}
