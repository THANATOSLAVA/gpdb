package utils

type KafkaLoaderCombined struct {
}

func (loader KafkaLoaderCombined) KafkaLoaderEndEOF(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof"})
	return output, err
}

func (loader KafkaLoaderCombined) KafkaLoaderEndEOFVerbose(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof", "--verbose"})
	return output, err
}
func (loader KafkaLoaderCombined) KafkaLoaderForceEarliestEndEOF(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof", "--force-reset-earliest"})
	return output, err
}

func (loader KafkaLoaderCombined) KafkaLoaderForceLatestEndEOF(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof", "--force-reset-latest"})
	return output, err
}

func (loader KafkaLoaderCombined) KafkaLoaderNoReuseEOF(config string) (string, error) {
	output, _, err := gpsscliArgs(config, []string{"--quit-at-eof", "--no-reuse"})
	return output, err
}

//load without --quit-at-eof
func (loader KafkaLoaderCombined) KafkaLoader(config string) (string, string, error) {
	output, jobID, err := KafkaSubmit(config)
	if err != nil {
		return output, "", err
	}
	output, err = KafkaCommandArgs([]string{"start", jobID})
	return output, jobID, err
}

func (loader KafkaLoaderCombined) KafkaLoaderVerbose(config string) (string, string, error) {
	return gpsscliArgs(config, []string{"--verbose"})
}

func (loader KafkaLoaderCombined) KafkaLoaderForceEarliest(config string) (string, string, error) {
	return gpsscliArgs(config, []string{"--force-reset-earliest"})
}

func (loader KafkaLoaderCombined) KafkaLoaderForceLatest(config string) (string, string, error) {
	return gpsscliArgs(config, []string{"--force-reset-latest"})
}

func (loader KafkaLoaderCombined) KafkaLoaderDebug(config string, port string) (string, string, error) {
	return gpsscliArgs(config, []string{"--debug-port", port})
}
