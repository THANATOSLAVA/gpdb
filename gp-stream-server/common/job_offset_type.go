package common

// JobOffsetType
const (
	// JobOffsetTypeNothing means no force offset
	JobOffsetTypeNothing = iota
	// JobOffsetTypeFromEarliest  means reset offset from earliest history
	JobOffsetTypeFromEarliest
	// JobOffsetTypeFromLatest means reset offset from latest history
	JobOffsetTypeFromLatest
	// JobOffsetTypeFromTimestamp means reset from a specific timesatmp that it can be tranformed to a offset which is accepted by the Reader
	JobOffsetTypeFromTimestamp
)
