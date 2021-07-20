package parse

import (
	"errors"

	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/util"
)

var errEmptyPB = errors.New("empty pb")

// ConfigConvert converts v1/v2 style config to new style config.
func ConfigConvert(content []byte) (replacement []byte, err error) {
	defer func() { err = util.ErrWrapf(err, "ConfigConvert failed") }()
	b, err := parseContentByBootstrap(content)
	if nil != err {
		return
	}
	if b.MatchStyle() {
		// there is no need to convert, it's already new style config
		return content, err
	}
	// content to jobconfig
	jc, err := parseContentByConfigV1AndV2(content)
	if nil != err {
		return
	}
	// jobconfig to pb
	pb, err := common.JobConfig2SubmitJobRequest(jc)
	if nil != err {
		return
	}
	// pb to yaml content
	replacement, err = Pb2Yaml(pb)
	return
}

// Pb2Yaml converts pb(api.SubmitJobRequest) to yaml content.
// pb to Bootstrap, and generate yaml content
func Pb2Yaml(pb *api.SubmitJobRequest) (content []byte, err error) {
	defer func() { err = util.ErrWrapf(err, "Pb2Yaml failed") }()
	pbWrap, err := newPbWrap(pb)
	if nil != err {
		return
	}
	b, err := pbWrap.bootstrap()
	if err != nil {
		return
	}
	content, err = b.Yaml()
	return
}

// pbWrap is a wrapper for pb(jopbapi.SubmitJobRequest) which is helpful to conversion between pb and Bootstrap
type pbWrap struct {
	pb *api.SubmitJobRequest
}

func newPbWrap(pb *api.SubmitJobRequest) (w *pbWrap, err error) {
	if nil == pb {
		err = errEmptyPB
		return
	}
	w = &pbWrap{
		pb: pb,
	}
	return
}

func (w *pbWrap) bootstrap() (b *Bootstrap, err error) {
	defer func() { err = util.ErrWrap(err, "PBWrap Bootstrap failed") }()
	if nil == w.pb {
		return
	}
	t, err := w.omniTarget()
	if nil != err {
		return
	}
	s, err := w.omniSource()
	if nil != err {
		return
	}
	c, err := w.omniChannel()
	if nil != err {
		return
	}
	o, err := w.omniJobOption()
	if nil != err {
		return
	}
	b, err = newBootstrap(t, s, c, o)
	return
}

func (w *pbWrap) omniTarget() (target *OmniTarget, err error) {
	if nil == w.pb.GetTarget() {
		return
	}
	if t := w.pb.GetTarget().GetGpdb(); nil != t {
		target = &OmniTarget{
			Host:     t.GetHost(),
			Port:     int(t.GetPort()),
			User:     t.GetUser(),
			Password: t.GetPassword(),
			Database: t.GetDatabase(),
			Schema:   t.GetSchema(),
			Table:    t.GetTable(),
		}
	}
	return
}

func (w *pbWrap) omniSource() (source *OmniSource, err error) {
	var k *OmniKafkaSource
	var f *OmniFileSource
	s := w.pb.GetSource()
	switch {
	case nil == s:
		return
	case nil != s.GetKafka():
		k, err = w.omniKafkaSource()
	case nil != s.GetFile():
		f, err = w.omniFileSource()
	}
	source = &OmniSource{Kafka: k, File: f}
	return
}

func (w *pbWrap) omniChannel() (channel *OmniChannel, err error) {
	if w.pb.GetChannel() == nil {
		return
	}
	ch := w.pb.GetChannel().GetGpdbExternalTable()
	if nil == ch {
		return
	}
	gpch, err := w.omniGreenplumChannel()
	if nil != err {
		return
	}
	channel = &OmniChannel{
		GpdbChannel: gpch,
	}
	return
}

func (w *pbWrap) omniJobOption() (option *OmniJobOption, err error) {
	in := w.pb.GetJobOption()
	if nil == in {
		return
	}
	option = &OmniJobOption{
		Name:                in.GetName(),
		Schedule:            w.omniJobSchedule(in.GetSchedule()),
		SaveFailingBatch:    in.SaveFailingBatch,
		RecoverFailingBatch: in.RecoverFailingBatch,
		Consistency:         in.Consistency,
	}
	return
}

func (w *pbWrap) omniJobSchedule(in *api.Schedule) (out *OmniSchedule) {
	if nil == in {
		return
	}
	out = &OmniSchedule{
		MaxRetries:    int(in.GetMaxRetries()),
		RetryInterval: in.GetRetryInterval(),
	}
	return
}

func (w *pbWrap) omniGreenplumChannel() (channel *OmniGreenplumChannel, err error) {
	ch := w.pb.GetChannel().GetGpdbExternalTable()
	mode, err := w.omniMode()
	if nil != err {
		return
	}
	window, err := w.omniBatchWindow(ch.GetBatchWindow())
	if nil != err {
		return
	}
	channel = &OmniGreenplumChannel{
		Mode:        mode,
		BatchWindow: window,
		WorkSchema:  ch.GetWorkSchema(),
		ErrorLimit:  ch.GetErrorLimit(),
		Mapping:     ch.GetMapping(),
	}
	return
}

func (w *pbWrap) omniMode() (out *OmniMode, err error) {
	in := w.pb.GetChannel().GetGpdbExternalTable().GetMode()
	if nil == in {
		return
	}
	out = &OmniMode{
		Insert: w.omniInsertMode(in.GetInsert()),
		Update: w.omniUpdateMode(in.GetUpdate()),
		Merge:  w.omniMergeMode(in.GetMerge()),
	}
	return
}
func (w *pbWrap) omniInsertMode(in *api.InsertMode) (out *OmniInsertMode) {
	if nil == in {
		return
	}
	out = &OmniInsertMode{
		FilterExpression: in.GetFilterExpression(),
	}
	return
}

func (w *pbWrap) omniUpdateMode(in *api.UpdateMode) (out *OmniUpdateMode) {
	if nil == in {
		return
	}
	out = &OmniUpdateMode{
		FilterExpression: in.GetFilterExpression(),
		MatchColumns:     in.GetMatchColumns(),
		UpdateColumns:    in.GetUpdateColumns(),
		OrderColumns:     in.GetOrderColumns(),
		UpdateCondition:  in.GetUpdateCondition(),
	}
	return
}

func (w *pbWrap) omniMergeMode(in *api.MergeMode) (out *OmniMergeMode) {
	if nil == in {
		return
	}
	out = &OmniMergeMode{
		FilterExpression: in.GetFilterExpression(),
		MatchColumns:     in.GetMatchColumns(),
		UpdateColumns:    in.GetUpdateColumns(),
		OrderColumns:     in.GetOrderColumns(),
		UpdateCondition:  in.GetUpdateCondition(),
		DeleteCondition:  in.GetDeleteCondition(),
	}
	return
}

func (w *pbWrap) omniBatchWindow(in *api.BatchWindow) (out *OmniBatchWindow, err error) {
	if nil == in {
		return
	}
	out = &OmniBatchWindow{
		Batch:           w.omniBatch(in.GetBatch()),
		WindowSize:      int(in.GetWindowSize()),
		WindowStatement: in.GetWindowStatement(),
	}
	return
}

func (w *pbWrap) omniBatch(in *api.Batch) (out *OmniBatch) {
	if nil == in {
		return
	}
	out = &OmniBatch{
		MaxCount:       int(in.GetMaxCount()),
		IntervalMs:     int(in.GetIntervalMs()),
		IdleDurationMs: int(in.GetIdleDurationMs()),
	}
	return
}

func (w *pbWrap) omniFileSource() (fs *OmniFileSource, err error) {
	f := w.pb.GetSource().GetFile()
	content, err := w.omniSourceDataFormat(f.GetContent())
	if nil != err {
		return
	}
	meta, err := w.omniSourceDataFormat(f.GetMeta())
	if nil != err {
		return
	}
	fs = &OmniFileSource{
		URI:     f.GetUri(),
		Content: content,
		Meta:    meta,
	}
	return
}

func (w *pbWrap) omniKafkaSource() (ks *OmniKafkaSource, err error) {
	k := w.pb.GetSource().GetKafka()
	keyContent, err := w.omniSourceDataFormat(k.GetKeyContent())
	if nil != err {
		return
	}
	valueContent, err := w.omniSourceDataFormat(k.GetValueContent())
	if nil != err {
		return
	}
	meta, err := w.omniSourceDataFormat(k.GetMeta())
	if nil != err {
		return
	}
	ks = &OmniKafkaSource{
		Topic:          k.GetTopic(),
		Brokers:        k.GetBrokers(),
		Partitions:     k.GetPartitions(),
		KeyContent:     keyContent,
		ValueContent:   valueContent,
		Meta:           meta,
		RdkafkaProp:    k.GetRdkafkaProp(),
		FallbackOffset: common.GetFallbackOffsetFromSource(k),
	}
	return
}

func (w *pbWrap) omniSourceDataFormat(in *api.SourceDataFormat) (out *OmniSourceDataFormat, err error) {
	if nil == in {
		return
	}
	out = &OmniSourceDataFormat{
		Avro:      w.omniFormatAvro(in.GetAvro()),
		Binary:    w.omniFormatBinary(in.GetBinary()),
		CSV:       w.omniFormatCSV(in.GetCsv()),
		Delimited: w.omniFormatDelimited(in.GetDelimited()),
		JSON:      w.omniFormatJSON(in.GetJson()),
		Custom:    w.omniFormatCustom(in.GetCustom()),
	}
	return
}

func (w *pbWrap) omniFormatAvro(in *api.FormatAvro) (out *OmniFormatAvro) {
	if nil == in {
		return
	}
	return &OmniFormatAvro{
		SourceColumnName:       in.GetSourceColumnName(),
		SchemaURL:              in.GetSchemaUrl(),
		SchemaPathOnGpdb:       in.GetSchemaPathOnGpdb(),
		SchemaCaOnGpdb:         in.GetSchemaCaOnGpdb(),
		SchemaCertOnGpdb:       in.GetSchemaCertOnGpdb(),
		SchemaKeyOnGpdb:        in.GetSchemaKeyOnGpdb(),
		SchemaMinTlsVersion:    in.GetSchemaMinTlsVersion(),
		BytesToBase64:          in.GetBytesToBase64(),
		IgnoreDeserializeError: in.GetIgnoreDeserializeError(),
	}
}

func (w *pbWrap) omniFormatBinary(in *api.FormatBinary) (out *OmniFormatBinary) {
	if nil == in {
		return
	}
	return &OmniFormatBinary{
		SourceColumnName: in.GetSourceColumnName(),
	}
}

func (w *pbWrap) omniFormatCSV(in *api.FormatCSV) (out *OmniFormatCSV) {
	if nil == in {
		return
	}
	return &OmniFormatCSV{
		Columns:           w.omniIntermediateColumns(in.GetColumns()),
		Delimiter:         in.GetDelimiter(),
		Quote:             in.GetQuote(),
		Null:              in.GetNull(),
		Escape:            in.GetEscape(),
		ForceNotNull:      in.GetForceNotNull(),
		NewLine:           in.GetNewline(),
		FillMissingFields: in.GetFillMissingFields(),
		Header:            in.GetHeader(),
	}
}

func (w *pbWrap) omniFormatDelimited(in *api.FormatDelimited) (out *OmniFormatDelimited) {
	if nil == in {
		return
	}
	return &OmniFormatDelimited{
		Columns:   w.omniIntermediateColumns(in.GetColumns()),
		Delimiter: in.GetDelimiter(),
	}
}

func (w *pbWrap) omniFormatJSON(in *api.FormatJSON) (out *OmniFormatJSON) {
	if nil == in {
		return
	}
	return &OmniFormatJSON{
		Column: w.omniIntermediateColumn(in.GetColumn()),
	}
}

func (w *pbWrap) omniFormatCustom(in *api.FormatCustom) (out *OmniFormatCustom) {
	if nil == in {
		return
	}
	return &OmniFormatCustom{
		Columns: w.omniIntermediateColumns(in.GetColumns()),
		Name:    in.GetName(),
		Options: in.GetOptions(),
	}
}

func (w *pbWrap) omniIntermediateColumn(in *api.IntermediateColumn) (out *OmniIntermediateColumn) {
	if nil == in {
		return
	}
	return &OmniIntermediateColumn{
		Name: in.GetName(),
		Type: in.GetType(),
	}
}

func (w *pbWrap) omniIntermediateColumns(in []*api.IntermediateColumn) (out []*OmniIntermediateColumn) {
	if nil == in {
		return
	}
	out = make([]*OmniIntermediateColumn, len(in))
	for i, c := range in {
		out[i] = w.omniIntermediateColumn(c)
	}
	return
}
