package autofill

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hbollon/go-edlib"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/hamba/avro/v2"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/schemaregistry"
)

var _ Handler = (*AvroMappingHandler)(nil)

func init() {
	_handlers = append(_handlers, &AvroMappingHandler{})
}

type AvroMappingHandler struct {
}

func (h *AvroMappingHandler) handle(ctx context.Context, serverConfig *common.Config, jobConfig *jobconfig.JobConfig) (*jobconfig.JobConfig, error) {
	var (
		conn    db.GPDBConnection
		schema  avro.Schema
		columns map[string]Columns
		err     error
	)
	defer func() {
		if err != nil {
			gpss.Glogger.Errorf("error execute avro mapping handler, err: %v", err)
		}
	}()

	if conn, err = h.buildGPDBConnection(ctx, serverConfig, jobConfig); err != nil {
		return nil, err
	}
	defer conn.Close()

	if columns, err = h.describeTargetTables(jobConfig, conn); err != nil {
		return nil, err
	}
	if schema, err = h.readAvroSchema(ctx, jobConfig, conn); err != nil {
		return nil, err
	}
	if err = h.fillMappings(jobConfig, schema, columns); err != nil {
		return nil, err
	}
	return jobConfig, nil
}

func (h *AvroMappingHandler) ableToHandle(config *jobconfig.JobConfig) bool {
	// currently avro is used with kafka together
	if config.ForeignSourceKafka == nil {
		return false
	}
	var (
		value        shared.SourceDataFormatter
		isAvroFormat bool
	)
	if value = config.ForeignSourceKafka.Input.Value; value == nil {
		return false
	}
	_, isAvroFormat = value.(*shared.AvroSourceDataFormat)
	return isAvroFormat
}

func (h *AvroMappingHandler) buildGPDBConnection(ctx context.Context, serverConfig *common.Config, config *jobconfig.JobConfig) (conn db.GPDBConnection, err error) {
	var (
		dsn            *db.DataSourceName
		dbConfig       = config.ForeignSourceKafka.DBConnection
		connectionName = "gpss-autofill"
	)
	dsn = db.NewDataSourceName(dbConfig.Database, dbConfig.User, dbConfig.Password, dbConfig.Host, dbConfig.Port, connectionName)
	if certs := serverConfig.GetDatabaseClientSSLConfig(); certs != nil {
		dsn.CustomSSLCerts(certs.CertFile, certs.KeyFile, certs.CAFile)
	}
	return db.OpenDBConn(ctx, dsn)
}

func (h *AvroMappingHandler) readAvroSchema(ctx context.Context, config *jobconfig.JobConfig, conn db.GPDBConnection) (avro.Schema, error) {
	var (
		format  = config.ForeignSourceKafka.Input.Value.(*shared.AvroSourceDataFormat)
		schema  string
		brokers = config.ForeignSourceKafka.GetBrokers()
		topic   = config.ForeignSourceKafka.GetTopic()
		err     error
	)
	if format.SchemaPathOnGpdb != "" {
		// read the schema file from gpdb server file system
		gpss.Glogger.Infof("read avro schema from gpdb, path: %s", format.SchemaPathOnGpdb)
		if schema, err = conn.ReadFile(format.SchemaPathOnGpdb); err != nil {
			return nil, err
		}
	} else if format.SchemaURL != "" {
		gpss.Glogger.Infof("read avro schema from schema registry, url: %s", format.SchemaURL)
		// read schema from confluent schema registry
		if schema, err = h.readSchemaFromSchemaRegistry(ctx, conn, format, brokers, topic, config.ForeignSourceKafka.GetProperties()); err != nil {
			return nil, err
		}
	} else {
		return nil, errors.New("SCHEMA_REGISTRY_ADDR and SCHEMA_PATH_ON_GPDB can't be empty at the same time")
	}
	return avro.Parse(schema)
}

// readSchemaFromSchemaRegistry will read schema from schema registry
// we will try to get the schema in the following ways:
// 1. try to consume a message from topic, because the first 4 bytes of message is schema id
// 2. if we're not able to consume a message from topic, then try to send request to schema registry to query schema according to topic name
func (h *AvroMappingHandler) readSchemaFromSchemaRegistry(ctx context.Context, conn db.GPDBConnection, avroFormat *shared.AvroSourceDataFormat, brokers, topic string, properties map[string]string) (schema string, err error) {
	defer func() {
		if len(schema) > 0 {
			gpss.Glogger.Infof("schema: %s", schema)
		}
	}()
	var (
		sr       *schemaregistry.SchemaRegistry
		schemaId uint32
	)
	if sr, err = h.initSchemaRegistry(conn, avroFormat); err != nil {
		return "", err
	}

	// 1.try to consume a message and extract schema id
	gpss.Glogger.Infof("try to query schema from schema registry by schema id")
	if schemaId, err = h.readSchemaIdFromMessage(brokers, topic, properties); err != nil {
		gpss.Glogger.Warnf("unable to read message from topic: %s, err: %v", topic, err)
	} else {
		gpss.Glogger.Infof("got schema id: %d from message in topic: %s", schemaId, topic)
		if schema, err = sr.GetSchema(ctx, schemaId); err != nil {
			gpss.Glogger.Warnf("unable to query schema from schema registry, id: %d, err: %v", schemaId, err)
		} else {
			return schema, nil
		}
	}

	// 2.try to query schema with topic, the subject name is <topic>-value by default for message value
	// see: https://docs.confluent.io/platform/current/schema-registry/fundamentals/serdes-develop/index.html#how-the-naming-strategies-work
	gpss.Glogger.Infof("try to query schema from schema registry by topic name")
	if schema, err = sr.GetLatestSchema(ctx, fmt.Sprintf("%s-value", topic)); err != nil {
		gpss.Glogger.Warnf("unable to query schema from schema registry, topic: %s, err: %v", topic, err)
		return "", err
	}
	return schema, nil
}

func (h *AvroMappingHandler) initSchemaRegistry(conn db.GPDBConnection, avroFormat *shared.AvroSourceDataFormat) (*schemaregistry.SchemaRegistry, error) {
	var (
		caFile   string
		certFile string
		keyFile  string
		err      error
	)

	if len(avroFormat.SchemaCaOnGpdb) > 0 {
		if caFile, err = h.downloadToTmpFile(conn, avroFormat.SchemaCaOnGpdb); err != nil {
			return nil, err
		}
		defer os.Remove(caFile)
	}

	if len(avroFormat.SchemaCertOnGpdb) > 0 {
		if certFile, err = h.downloadToTmpFile(conn, avroFormat.SchemaCertOnGpdb); err != nil {
			return nil, err
		}
		defer os.Remove(certFile)
	}

	if len(avroFormat.SchemaKeyOnGpdb) > 0 {
		if keyFile, err = h.downloadToTmpFile(conn, avroFormat.SchemaKeyOnGpdb); err != nil {
			return nil, err
		}
		defer os.Remove(keyFile)
	}
	return schemaregistry.New(avroFormat.SchemaURL,
		schemaregistry.WithCA(caFile),
		schemaregistry.WithCert(certFile),
		schemaregistry.WithKey(keyFile),
		schemaregistry.WithMinTlsVersion(avroFormat.SchemaMinTlsVersion),
	)
}

func (h *AvroMappingHandler) readSchemaIdFromMessage(brokers, topic string, srcProperties map[string]string) (uint32, error) {
	const (
		groupId = "_gpss_autofill_query_schema"
		timeout = 5 * time.Second
	)
	var (
		consumer   *kafka.Consumer
		msg        *kafka.Message
		schemaId   uint32
		properties = make(map[string]string, len(srcProperties))
		configMap  = &kafka.ConfigMap{}
		err        error
	)
	// clone a properties map
	for k, v := range srcProperties {
		properties[k] = v
	}
	properties["group.id"] = groupId
	properties["enable.auto.commit"] = "false"
	properties["bootstrap.servers"] = brokers
	for k, v := range properties {
		if err = configMap.SetKey(k, v); err != nil {
			return 0, err
		}
	}

	if consumer, err = kafka.NewConsumer(configMap); err != nil {
		return 0, err
	}
	defer consumer.Close()

	var (
		meta            *kafka.Metadata
		topicPartitions []kafka.TopicPartition
	)
	if meta, err = consumer.GetMetadata(&topic, false, int(timeout.Milliseconds())); err != nil {
		return 0, err
	}
	for _, t := range meta.Topics {
		for _, p := range t.Partitions {
			topicPartitions = append(topicPartitions, kafka.TopicPartition{
				Topic:     &topic,
				Partition: p.ID,
				Offset:    kafka.OffsetBeginning,
			})
		}
	}
	if err = consumer.Assign(topicPartitions); err != nil {
		return 0, err
	}
	defer func() {
		_ = consumer.Unassign()
	}()

	if msg, err = consumer.ReadMessage(timeout); err != nil {
		return 0, err
	}
	// we can get schema id from the first 5 bytes of the message
	// see: https://docs.confluent.io/platform/current/schema-registry/fundamentals/serdes-develop/index.html#messages-wire-format
	if msg == nil || len(msg.Value) < 5 {
		return 0, fmt.Errorf("kafka message value length: %d is less than 5, can't read schema id", len(msg.Value))
	}
	schemaId = binary.BigEndian.Uint32(msg.Value[1:5])
	return schemaId, nil
}

func (h *AvroMappingHandler) downloadToTmpFile(conn db.GPDBConnection, path string) (string, error) {
	var (
		content string
		file    *os.File
		err     error
	)
	if content, err = conn.ReadFile(path); err != nil {
		return "", err
	}
	if file, err = os.CreateTemp("/tmp", "gpss-autofill-*"); err != nil {
		return "", err
	}
	if _, err = file.WriteString(content); err != nil {
		return "", err
	}
	defer file.Close()
	return file.Name(), nil
}

func (h *AvroMappingHandler) describeTargetTables(config *jobconfig.JobConfig, conn db.GPDBConnection) (map[string]Columns, error) {
	var (
		result          = make(map[string]Columns)
		tableWithSchema string
		columns         Columns
		err             error
	)
	for _, output := range config.ForeignSourceKafka.GetGreenplumOutputs() {
		if tableWithSchema, columns, err = h.describeTargetTable(output, conn); err != nil {
			return nil, err
		}
		result[tableWithSchema] = columns
	}
	return result, nil
}

type Columns []db.ColumnType

func (h *AvroMappingHandler) describeTargetTable(output *shared.ConfigGreenplumOutput, conn db.GPDBConnection) (string, Columns, error) {
	var (
		columns []db.ColumnType
		err     error
	)
	if columns, err = conn.DescribeTable(output.Schema, output.Table); err != nil {
		return "", nil, err
	}
	return h.tableWithSchema(output.Schema, output.Table), columns, nil
}

func (h *AvroMappingHandler) tableWithSchema(schema, table string) string {
	return fmt.Sprintf("%s.%s", schema, table)
}

func (h *AvroMappingHandler) fillMappings(jobConfig *jobconfig.JobConfig, schema avro.Schema, columns map[string]Columns) error {
	var (
		recordSchema *avro.RecordSchema
		isRecordType bool
		// root is the column name representing json root
		root string
		err  error
	)
	if recordSchema, isRecordType = schema.(*avro.RecordSchema); !isRecordType {
		return errors.New("avro schema must be a record schema")
	}
	if inputColumns := jobConfig.ForeignSourceKafka.Input.Value.GetColumns(); len(inputColumns) > 0 {
		root = inputColumns[0].Name
	}
	for _, output := range jobConfig.ForeignSourceKafka.GetGreenplumOutputs() {
		if err = h.fillMappingsForOutput(root, output, recordSchema.Fields(), columns[h.tableWithSchema(output.Schema, output.Table)]); err != nil {
			return err
		}
	}
	return nil
}

func (h *AvroMappingHandler) fillMappingsForOutput(root string, output *shared.ConfigGreenplumOutput, fields []*avro.Field, columns Columns) error {
	var alreadyMappedColumns = make(map[string]struct{})
	for _, mapping := range output.Mapping {
		alreadyMappedColumns[strings.ToLower(mapping.Name)] = struct{}{}
	}

	for _, column := range columns {
		// maybe user has already set the mapping, then we will not update it
		// we can only fill mappings for columns that exists in target table but not exist in mapping
		if _, ok := alreadyMappedColumns[column.Name()]; ok {
			continue
		}

		if field, err := h.findBestMatchAvroField(fields, column); err != nil {
			gpss.Glogger.Errorf("can't find match avro field for column: %s, error: %v", column.Name(), err)
		} else {
			output.Mapping = append(output.Mapping, h.createMapping(root, field, column))
		}
	}
	return nil
}

// findBestMatchAvroField will try to find a best-match avro field for given column among all fields
// We calculate the levenshtein distances between field name and column name to evaluate their similarity
// see: https://en.wikipedia.org/wiki/Levenshtein_distance
func (h *AvroMappingHandler) findBestMatchAvroField(fields []*avro.Field, column db.ColumnType) (*avro.Field, error) {
	var (
		similarity    float32
		maxSimilarity float32
		columnName    = column.Name()
		bestMatch     *avro.Field
		err           error
	)
	for _, field := range fields {
		if similarity, err = edlib.StringsSimilarity(columnName, strings.ToLower(field.Name()), edlib.Levenshtein); err != nil {
			return nil, err
		}
		if similarity == 1.0 {
			// strings are equal, there is no need to compare the other strings
			return field, nil
		}
		if similarity > maxSimilarity {
			maxSimilarity = similarity
			bestMatch = field
		}
	}
	return bestMatch, nil
}

// createMapping will create a Name -> Expression mapping according to field and column
func (h *AvroMappingHandler) createMapping(root string, field *avro.Field, column db.ColumnType) shared.ColumnMap {
	const defaultExpression = "# replace me"
	var (
		expression string
	)
	switch t := field.Type().(type) {
	case *avro.PrimitiveSchema:
		// e.g. Value->>'salary'
		// the special type "decimal" is a primitive type too
		expression = fmt.Sprintf("%s->>'%s'", root, field.Name())
	case *avro.UnionSchema:
		for _, s := range t.Types() {
			// we can only process union types containing primitive type
			if ps, ok := s.(*avro.PrimitiveSchema); ok {
				// e.g. Value->'__source_db'->>'string' Value->'__ts_ms'->>'long'
				expression = fmt.Sprintf("%s->'%s'->>'%s'", root, field.Name(), ps.Type())
			}
		}
	default:
		// we don't know how to process the schema, so leave a hint to user
		expression = defaultExpression
	}
	expression = h.convertToColumnType(expression, column)
	return shared.ColumnMap{Name: column.Name(), Expression: expression}
}

// createMapping will create a Name -> Expression mapping according to field and column
// the default behavior will just append ::columnType to the expression, e.g. expression -> (expression)::text
// but for some special types, we may need to invoke specific function to cast them to column type,
// we may not be able to list all possible cases one time, so we need to add cases gradually according to user's feedback...
func (h *AvroMappingHandler) convertToColumnType(expression string, column db.ColumnType) string {
	switch strings.ToLower(column.DatabaseTypeName()) {
	case "timestamptz":
		// for timestamp type, we will try to use function to_timestamp to convert the value,
		// e.g. to_timestamp((Value->'__ts_ms'->>'long')::int8)
		// however the result may not be correct, it depends on the unit of the source data,
		// if the unit is second, to_timestamp((Value->'__ts_ms'->>'long')::int8) is ok,
		// but if the unit is millisecond, the correct expression should be to_timestamp((Value->'__ts_ms'->>'long')::int8/1000),
		// in this case, user should correct the expression manually...
		expression = fmt.Sprintf("to_timestamp((%s)::int8)", expression)
	case "timestamp":
		expression = fmt.Sprintf("to_timestamp((%s)::int8)", expression)
	}
	// for most cases, direct casting is enough...
	return fmt.Sprintf("(%s)::%s", expression, column.DatabaseTypeName())
}
