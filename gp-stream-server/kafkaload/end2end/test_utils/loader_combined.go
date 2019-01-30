package utils

type KafkaLoaderCombined struct {
}
type GpssCmdsController struct {
	err    error
	output string
	jobid  string
}

func (ctrl *GpssCmdsController) JobID() string {
	return ctrl.jobid
}

func (ctrl *GpssCmdsController) Wait() (string, error) {
	KafkaStopEOF(ctrl.jobid)
	return ctrl.output, ctrl.err
}

func (loader KafkaLoaderCombined) KafkaLoaderEndEOF(config string, opts ...KafkaLoaderOption) (string, error) {
	var options options
	options.args = []string{"--quit-at-eof"}
	for _, opt := range opts {
		opt(&options)
	}
	return gpsscliArgs(config, options.args)
}

//load without --quit-at-eof
func (loader KafkaLoaderCombined) KafkaLoader(config string, opts ...KafkaLoaderOption) KafkaLoaderControler {

	ctrl := &GpssCmdsController{}
	output, jobID, err := KafkaSubmit(config)
	ctrl.output = output
	ctrl.jobid = jobID
	if err != nil {
		ctrl.err = err
		return ctrl
	}
	var options options
	options.args = []string{"start", jobID}
	for _, opt := range opts {
		opt(&options)
	}
	output, err = KafkaCommandArgs(options.args)
	ctrl.output = output
	ctrl.jobid = jobID
	ctrl.err = err
	return ctrl
}
