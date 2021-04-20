#ifndef GP_JSON_H
#define GP_JSON_H

#include "fmgr.h"
#include "lib/stringinfo.h"
#include "utils/jsonapi.h"

extern void gp_pg_parse_json(JsonLexContext *lex, JsonSemAction *sem);
#endif   /* GP_JSON_H */
