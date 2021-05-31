#ifndef GP_JSON_H
#define GP_JSON_H

#include "fmgr.h"
#include "lib/stringinfo.h"
#include "gp_jsonapi.h"

extern Datum gp_json_in(PG_FUNCTION_ARGS);
extern Datum gp_json_out(PG_FUNCTION_ARGS);
extern Datum gp_json_recv(PG_FUNCTION_ARGS);
extern Datum gp_json_send(PG_FUNCTION_ARGS);
extern bool checkTypeByName(Oid typeOid, char *typeName);
extern bool checkIsGpjsonType(Oid typeOid);
extern Datum json_to_gp_json(PG_FUNCTION_ARGS);
#endif   /* GP_JSON_H */
