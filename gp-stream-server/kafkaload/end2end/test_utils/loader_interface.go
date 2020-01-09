package utils

type options struct {
	args []string
}

type KafkaLoaderOption func(*options)

func EndEOF() KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--quit-at-eof")
	}
}

func Verbose() KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--verbose")
	}
}

func ForceEarliest() KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--force-reset-earliest")
	}
}

func ForceLatest() KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--force-reset-latest")
	}
}

func ForceTimestamp(timestampMillisecond string) KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--force-reset-timestamp")
		o.args = append(o.args, timestampMillisecond)
	}
}

func Debug(port string) KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--debug-port")
		o.args = append(o.args, port)
	}
}

func NoReuse() KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--no-reuse")
	}
}

func RemoteGpss(hostname string) KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--gpss-host")
		o.args = append(o.args, hostname)
	}
}

func RandomExternalTable() KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--random-external-table")
	}
}

func Name(name string) KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--name")
		o.args = append(o.args, name)
	}
}

//NoCheckCA append --no-check-ca option
func NoCheckCA() KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--no-check-ca")
	}
}

func CliConfig(config string) KafkaLoaderOption {
	return func(o *options) {
		o.args = append(o.args, "--config")
		o.args = append(o.args, config)
	}
}

type KafkaLoaderControler interface {
	Wait() (string, error)
	// StartResult seems no use
	StartResult() (string, error)
	JobID() string
}

type KafkaLoader interface {
	KafkaLoader(config string, options ...KafkaLoaderOption) KafkaLoaderControler
	KafkaLoaderEndEOF(config string, options ...KafkaLoaderOption) (string, error)
}
