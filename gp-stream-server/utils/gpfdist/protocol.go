package gpfdist

// some constants related to gpfdist protocol,
// refer:
//
//	https://greenplum.org/readable-external-protocol-gpfdist/
//	https://greenplum.org/introduction-writable-gpfdist/
//
// for more explanations.
const (
	HeaderTransactionId   = "X-GP-XID"
	HeaderCommandId       = "X-GP-CID"
	HeaderScanCounter     = "X-GP-SN"
	HeaderSegmentId       = "X-GP-SEGMENT-ID"
	HeaderSegmentCount    = "X-GP-SEGMENT-COUNT"
	HeaderLineDelimLength = "X-GP-LINE-DELIM-LENGTH"
	HeaderProtocol        = "X-GP-PROTO"
	HeaderGpfdistVersion  = "X-GPFDIST-VERSION"
	HeaderSequenceNumber  = "X-GP-SEQ"
	HeaderWriteDone       = "X-GP-DONE"

	ProtocolV0 = "0"
	ProtocolV1 = "1"

	MessageTypeFileName   = 'F'
	MessageTypeOffset     = 'O'
	MessageTypeData       = 'D'
	MessageTypeError      = 'E'
	MessageTypeLineNumber = 'L'

	// ProtocolPartLimit is the max transfer size for single data block.
	// The theoretical limit is 2GB due to 32 bits signed length.
	// Just use 1MB as a practical number here. If a single RowData is greater
	// than this, it will be split into multiple data blocks.
	ProtocolPartLimit = 1 * 1024 * 1024
)
