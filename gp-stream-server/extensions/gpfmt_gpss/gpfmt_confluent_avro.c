#include "postgres.h"
#include "fmgr.h"
#include "funcapi.h"

#include "access/formatter.h"
#include "catalog/pg_proc.h"
#include "utils/builtins.h"
#include "utils/memutils.h"
#include "utils/typcache.h"
#include "utils/syscache.h"
#include "lib/stringinfo.h"

#include "libserdes/serdes.h"
#include "libserdes/serdes-avro.h"
#include "gpfmt_confluent_avro.h"

/* Do the module magic dance */
PG_MODULE_MAGIC;
PG_FUNCTION_INFO_V1(confluent_avro_import);

