package common

type OffsetHistoryStore interface {
	// QueryOffset returns partition -> offset mapping for the topic or stream
	QueryOffset() (map[string]int64, error)

	// SaveOffset saves partition -> offset mapping for the topic or stream
	SaveOffset(offsets map[string]int64, startTime string, endTime string) error
}

var _ OffsetHistoryStore = (*DummyOffsetHistoryStore)(nil)

// DummyOffsetHistoryStore is a dummy offset history store
// It's used for those jobs which don't need a really offset history store
type DummyOffsetHistoryStore struct{}

func (store *DummyOffsetHistoryStore) QueryOffset() (map[string]int64, error) {
	return nil, nil
}

func (store *DummyOffsetHistoryStore) SaveOffset(_ map[string]int64, _ string, _ string) error {
	return nil
}
