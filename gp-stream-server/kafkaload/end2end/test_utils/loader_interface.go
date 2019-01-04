package utils

type KafkaLoader interface {
	KafkaLoaderEndEOF(config string) (string, error)
	KafkaLoaderEndEOFVerbose(config string) (string, error)
	KafkaLoaderForceEarliestEndEOF(config string) (string, error)
	KafkaLoaderForceLatestEndEOF(config string) (string, error)
	KafkaLoaderNoReuseEOF(config string) (string, error)

	//load without --quit-at-eof
	KafkaLoader(config string) (string, string, error)
	KafkaLoaderVerbose(config string) (string, string, error)
	KafkaLoaderForceEarliest(config string) (string, string, error)
	KafkaLoaderForceLatest(config string) (string, string, error)
	KafkaLoaderDebug(config string, port string) (string, string, error)
}
