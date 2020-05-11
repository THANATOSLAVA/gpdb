#include "gpfmt_gpss.h"

/* Do the module magic dance */
PG_MODULE_MAGIC;
PG_FUNCTION_INFO_V1(delimited_import);
PG_FUNCTION_INFO_V1(json_export);
PG_FUNCTION_INFO_V1(json_import);
PG_FUNCTION_INFO_V1(avro_import);
PG_FUNCTION_INFO_V1(avro_export);
PG_FUNCTION_INFO_V1(binary_import);
PG_FUNCTION_INFO_V1(confluent_avro_import);
PG_FUNCTION_INFO_V1(multi_container_import);
PG_FUNCTION_INFO_V1(kafka_export);
