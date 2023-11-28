package common

type TableOffsets struct {
	offsets map[string]int64
	table   string
}

func (t TableOffsets) GetOffset(stream string) int64 {
	return t.offsets[stream]
}

func (t TableOffsets) GetOffsets() map[string]int64 {
	return t.offsets
}

func NewTableOffsets(offsets map[string]int64, table string) TableOffsets {
	return TableOffsets{offsets: offsets, table: table}
}

type OffsetHistoryStore interface {
	Lock() error

	Unlock() error

	// QueryOffset returns partition -> offset mapping for the topic or stream
	QueryOffset() ([]TableOffsets, error)

	// SaveOffset saves partition -> offset mapping for the topic or stream
	SaveOffset(beginOffsets, endOffsets map[string]int64, startTime string, endTime string) error
}

var _ OffsetHistoryStore = (*DummyOffsetHistoryStore)(nil)

// DummyOffsetHistoryStore is a dummy offset history store
// It's used for those jobs which don't need a really offset history store
type DummyOffsetHistoryStore struct{}

func (store *DummyOffsetHistoryStore) Lock() error {
	return nil
}

func (store *DummyOffsetHistoryStore) Unlock() error {
	return nil
}

func (store *DummyOffsetHistoryStore) QueryOffset() ([]TableOffsets, error) {
	return nil, nil
}

func (store *DummyOffsetHistoryStore) SaveOffset(_, _ map[string]int64, _ string, _ string) error {
	return nil
}

func NewDummyOffsetHistoryStore() OffsetHistoryStore {
	return &DummyOffsetHistoryStore{}
}
