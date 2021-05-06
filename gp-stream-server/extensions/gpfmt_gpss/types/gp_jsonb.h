/*-------------------------------------------------------------------------
 *
 * gp_jsonb.h
 *	  Declarations for jsonb data type support.
 *
 * Copyright (c) 1996-2014, PostgreSQL Global Development Group
 *
 * src/include/utils/jsonb.h
 *
 *-------------------------------------------------------------------------
 */
#ifndef __GP_JSONB_H__
#define __GP_JSONB_H__

#include "lib/stringinfo.h"
#include "utils/array.h"
#include "utils/numeric.h"

/* I/O routines */
extern Datum gp_jsonb_in(PG_FUNCTION_ARGS);
extern Datum gp_jsonb_out(PG_FUNCTION_ARGS);
extern Datum gp_jsonb_recv(PG_FUNCTION_ARGS);
extern Datum gp_jsonb_send(PG_FUNCTION_ARGS);
extern bool checkIsGpjsonbType(Oid typeOid);
#endif   /* __GP_JSONB_H__ */
