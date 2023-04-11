package utils

type KafkaLoaderCombined struct {
}
type GpssCmdsController struct {
	err     error
	output  string
	jobid   string
	jobName string
}

func (ctrl *GpssCmdsController) JobID() string {
	return ctrl.jobid
}

func (ctrl *GpssCmdsController) JobName() string {
	return ctrl.jobName
}

func (ctrl *GpssCmdsController) StartResult() (string, error) {
	return ctrl.output, ctrl.err
}

func (ctrl *GpssCmdsController) Wait() (string, error) {
	return KafkaStopEOF(ctrl.jobid)
}

func (loader *KafkaLoaderCombined) KafkaLoaderEndEOF(config string, opts ...KafkaLoaderOption) (string, error) {
	var options options
	options.args = []string{"--quit-at-eof"}
	for _, opt := range opts {
		opt(&options)
	}
	return gpsscliArgs(config, options.args)
}

// load without --quit-at-eof
func (loader *KafkaLoaderCombined) KafkaLoader(config string, opts ...KafkaLoaderOption) KafkaLoaderControler {

	ctrl := &GpssCmdsController{}
	output, jobID, err := KafkaSubmit(config)
	ctrl.output = output
	ctrl.jobid = jobID
	ctrl.jobName = GetJobNameFromLog(output)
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
