/*
 *	pg_upgrade_support.c
 *
 *	server-side functions to set backend global variables
 *	to control oid and relfilenode assignment, and do other special
 *	hacks needed for pg_upgrade.
 *
 *	Copyright (c) 2010-2014, PostgreSQL Global Development Group
 *	contrib/pg_upgrade_support/pg_upgrade_support.c
 */

#include "postgres.h"
#include "fmgr.h"
#include "funcapi.h"
#include "access/transam.h"
#include "catalog/binary_upgrade.h"
#include "catalog/namespace.h"
#include "catalog/oid_dispatch.h"
#include "catalog/pg_authid.h"
#include "catalog/pg_class.h"
#include "catalog/pg_enum.h"
#include "catalog/pg_namespace.h"
#include "catalog/pg_tablespace.h"
#include "catalog/pg_type.h"
#include "cdb/cdbvars.h"
#include "commands/extension.h"
#include "miscadmin.h"
#include "nodes/nodeFuncs.h"
#include "rewrite/rewriteHandler.h"
#include "utils/array.h"
#include "utils/builtins.h"
#include "utils/lsyscache.h"
#include "utils/syscache.h"

/* THIS IS USED ONLY FOR PG >= 9.0 */

#ifdef PG_MODULE_MAGIC
PG_MODULE_MAGIC;
#endif

extern PGDLLIMPORT Oid binary_upgrade_next_toast_pg_type_oid;

extern PGDLLIMPORT Oid binary_upgrade_next_toast_pg_class_oid;

typedef struct
{
	Oid reloid;
	int attnum;
} RemovedColumnStatic;

typedef struct
{
	const char *relname;
	int attnum;
} RemovedColumnDynamic;

typedef struct {
	List *rtableStack;
} RemovedColumnsWalkerContext;

#define GET_STR(textp) DatumGetCString(DirectFunctionCall1(textout, PointerGetDatum(textp)))

PG_FUNCTION_INFO_V1(set_next_pg_type_oid);
PG_FUNCTION_INFO_V1(set_next_array_pg_type_oid);
PG_FUNCTION_INFO_V1(set_next_toast_pg_type_oid);

PG_FUNCTION_INFO_V1(set_next_heap_pg_class_oid);
PG_FUNCTION_INFO_V1(set_next_index_pg_class_oid);
PG_FUNCTION_INFO_V1(set_next_toast_pg_class_oid);

PG_FUNCTION_INFO_V1(set_next_pg_enum_oid);
PG_FUNCTION_INFO_V1(set_next_pg_authid_oid);

PG_FUNCTION_INFO_V1(create_empty_extension);

PG_FUNCTION_INFO_V1(set_next_pg_namespace_oid);

PG_FUNCTION_INFO_V1(set_preassigned_oids);
PG_FUNCTION_INFO_V1(set_next_preassigned_tablespace_oid);

PG_FUNCTION_INFO_V1(view_has_anyarray_casts);
PG_FUNCTION_INFO_V1(view_has_unknown_casts);
PG_FUNCTION_INFO_V1(view_has_removed_operators);
PG_FUNCTION_INFO_V1(view_has_removed_functions);
PG_FUNCTION_INFO_V1(view_has_removed_types);
PG_FUNCTION_INFO_V1(view_has_changed_function_signatures);
PG_FUNCTION_INFO_V1(view_has_removed_columns);
PG_FUNCTION_INFO_V1(view_has_removed_tables);

static bool check_node_anyarray_walker(Node *node, void *context);
static bool check_node_unknown_walker(Node *node, void *context);
static bool check_node_removed_operators_walker(Node *node, void *context);
static bool check_node_removed_functions_walker(Node *node, void *context);
static bool check_node_removed_types_walker(Node *node, void *context);
static bool check_node_changed_function_signatures_walker(Node *node, void *context);
static bool check_node_removed_columns_walker(Node *node, RemovedColumnsWalkerContext *context);
static bool check_node_removed_tables_walker(Node *node, void *context);

Datum
set_next_pg_type_oid(PG_FUNCTION_ARGS)
{
	Oid			typoid = PG_GETARG_OID(0);
	Oid			typnamespaceoid = PG_GETARG_OID(1);
	char	   *typname = GET_STR(PG_GETARG_TEXT_P(2));

	AddPreassignedOidFromBinaryUpgrade(typoid, TypeRelationId, typname,
						typnamespaceoid, InvalidOid, InvalidOid);

	PG_RETURN_VOID();
}

Datum
set_next_array_pg_type_oid(PG_FUNCTION_ARGS)
{
	Oid			typoid = PG_GETARG_OID(0);
	Oid			typnamespaceoid = PG_GETARG_OID(1);
	char	   *typname = GET_STR(PG_GETARG_TEXT_P(2));

	AddPreassignedOidFromBinaryUpgrade(typoid, TypeRelationId, typname,
						typnamespaceoid, InvalidOid, InvalidOid);

	PG_RETURN_VOID();
}

Datum
set_next_toast_pg_type_oid(PG_FUNCTION_ARGS)
{
	Oid			typoid = PG_GETARG_OID(0);
	Oid			typnamespaceoid = PG_GETARG_OID(1);
	char	   *typname = GET_STR(PG_GETARG_TEXT_P(2));

	binary_upgrade_next_toast_pg_type_oid++;

	AddPreassignedOidFromBinaryUpgrade(typoid, TypeRelationId, typname,
						typnamespaceoid, InvalidOid, InvalidOid);

	PG_RETURN_VOID();
}

Datum
set_next_heap_pg_class_oid(PG_FUNCTION_ARGS)
{
	Oid			reloid = PG_GETARG_OID(0);
	Oid			relnamespace = PG_GETARG_OID(1);
	char	   *relname = GET_STR(PG_GETARG_TEXT_P(2));

	AddPreassignedOidFromBinaryUpgrade(reloid, RelationRelationId, relname,
									   relnamespace, InvalidOid, InvalidOid);

	PG_RETURN_VOID();
}

Datum
set_next_toast_pg_class_oid(PG_FUNCTION_ARGS)
{
	Oid			reloid = PG_GETARG_OID(0);
	Oid			relnamespace = PG_GETARG_OID(1);
	char	   *relname = GET_STR(PG_GETARG_TEXT_P(2));

	binary_upgrade_next_toast_pg_class_oid++;

	AddPreassignedOidFromBinaryUpgrade(reloid, RelationRelationId, relname,
									   relnamespace, InvalidOid, InvalidOid);

	PG_RETURN_VOID();
}

Datum
set_next_index_pg_class_oid(PG_FUNCTION_ARGS)
{
	Oid			reloid = PG_GETARG_OID(0);
	Oid			relnamespace = PG_GETARG_OID(1);
	char	   *relname = GET_STR(PG_GETARG_TEXT_P(2));

	AddPreassignedOidFromBinaryUpgrade(reloid, RelationRelationId, relname,
									   relnamespace, InvalidOid, InvalidOid);

	PG_RETURN_VOID();
}

Datum
set_next_pg_enum_oid(PG_FUNCTION_ARGS)
{
	Oid			enumoid = PG_GETARG_OID(0);
	Oid			typeoid = PG_GETARG_OID(1);
	char	   *enumlabel = GET_STR(PG_GETARG_TEXT_P(2));

	AddPreassignedOidFromBinaryUpgrade(enumoid, EnumRelationId, enumlabel,
									   InvalidOid, typeoid, InvalidOid);

	PG_RETURN_VOID();
}

Datum
set_next_pg_authid_oid(PG_FUNCTION_ARGS)
{
	Oid			roleid = PG_GETARG_OID(0);
	char	   *rolename = GET_STR(PG_GETARG_TEXT_P(1));

	if (Gp_role == GP_ROLE_UTILITY)
	{
		AddPreassignedOidFromBinaryUpgrade(roleid, AuthIdRelationId, rolename,
										   InvalidOid, InvalidOid, InvalidOid);
	}

	PG_RETURN_VOID();
}

Datum
create_empty_extension(PG_FUNCTION_ARGS)
{
	text	   *extName = PG_GETARG_TEXT_PP(0);
	text	   *schemaName = PG_GETARG_TEXT_PP(1);
	bool		relocatable = PG_GETARG_BOOL(2);
	text	   *extVersion = PG_GETARG_TEXT_PP(3);
	Datum		extConfig;
	Datum		extCondition;
	List	   *requiredExtensions;

	if (PG_ARGISNULL(4))
		extConfig = PointerGetDatum(NULL);
	else
		extConfig = PG_GETARG_DATUM(4);

	if (PG_ARGISNULL(5))
		extCondition = PointerGetDatum(NULL);
	else
		extCondition = PG_GETARG_DATUM(5);

	requiredExtensions = NIL;
	if (!PG_ARGISNULL(6))
	{
		ArrayType  *textArray = PG_GETARG_ARRAYTYPE_P(6);
		Datum	   *textDatums;
		int			ndatums;
		int			i;

		deconstruct_array(textArray,
						  TEXTOID, -1, false, 'i',
						  &textDatums, NULL, &ndatums);
		for (i = 0; i < ndatums; i++)
		{
			text	   *txtname = DatumGetTextPP(textDatums[i]);
			char	   *extName = text_to_cstring(txtname);
			Oid			extOid = get_extension_oid(extName, false);

			requiredExtensions = lappend_oid(requiredExtensions, extOid);
		}
	}

	InsertExtensionTuple(text_to_cstring(extName),
						 GetUserId(),
					   get_namespace_oid(text_to_cstring(schemaName), false),
						 relocatable,
						 text_to_cstring(extVersion),
						 extConfig,
						 extCondition,
						 requiredExtensions);

	PG_RETURN_VOID();
}

Datum
set_next_pg_namespace_oid(PG_FUNCTION_ARGS)
{
	Oid			nspid = PG_GETARG_OID(0);
	char	   *nspname = GET_STR(PG_GETARG_TEXT_P(1));

	if (Gp_role == GP_ROLE_UTILITY)
	{
		AddPreassignedOidFromBinaryUpgrade(nspid, NamespaceRelationId, nspname,
										   InvalidOid, InvalidOid, InvalidOid);
	}

	PG_RETURN_VOID();
}

Datum
set_preassigned_oids(PG_FUNCTION_ARGS)
{
	ArrayType  *array = PG_GETARG_ARRAYTYPE_P(0);
	Datum	   *oids;
	int			nelems;
	int			i;

	deconstruct_array(array, OIDOID, sizeof(Oid), true, 'i',
					  &oids, NULL, &nelems);

	for (i = 0; i < nelems; i++)
	{
		Datum		oid = DatumGetObjectId(oids[i]);

		MarkOidPreassignedFromBinaryUpgrade(oid);
	}

	PG_RETURN_VOID();
}

Datum
set_next_preassigned_tablespace_oid(PG_FUNCTION_ARGS)
{
	Oid			tsoid = PG_GETARG_OID(0);
	char	   *objname = GET_STR(PG_GETARG_TEXT_P(1));

	if (Gp_role == GP_ROLE_UTILITY)
	{
		AddPreassignedOidFromBinaryUpgrade(tsoid, TableSpaceRelationId, objname,
		                                   InvalidOid, InvalidOid, InvalidOid);
	}

	PG_RETURN_VOID();
}

/*
 * Check for anyarray casts which may have corrupted the given view's definition
 * The corruption can result from the GPDB special handling for ANYARRAY types
 * in parse_coerce.c: coerce_type()
 */

Datum
view_has_anyarray_casts(PG_FUNCTION_ARGS)
{
	Oid			view_oid = PG_GETARG_OID(0);
	Relation 	rel = try_relation_open(view_oid, AccessShareLock, false);
	Query		*viewquery;
	bool		found;

	if (rel == NULL)
		elog(ERROR, "Could not open relation file for relation oid %u", view_oid);

	if(rel->rd_rel->relkind == RELKIND_VIEW)
	{
		viewquery = get_view_query(rel);
		found = query_tree_walker(viewquery, check_node_anyarray_walker, NULL, 0);
	}
	else
		found = false;

	relation_close(rel, AccessShareLock);

	PG_RETURN_BOOL(found);
}

static bool
check_node_anyarray_walker(Node *node, void *context)
{
	Assert(context == NULL);

	if (node == NULL)
		return false;

	/*
	 * Look only at Consts since the GPDB special handling hack for ANYARRAY
	 * types is only applied to Consts. See parse_coerce.c: coerce_type()
	 */
	if (IsA(node, Const))
	{
		Const *constant = (Const *) node;
		/*
		 * Check to see if the constant has an anyarray cast. If the constant's
		 * value is NULL, disregard. This is because NULL::anyarray is a valid
		 * expression and is encountered in the pg_stats catalog view.
		 */
		return constant->consttype == ANYARRAYOID && !constant->constisnull;
	}
	else if (IsA(node, Query))
	{
		/* recurse into subselects and ctes */
		Query *query = (Query *) node;
		return query_tree_walker(query, check_node_anyarray_walker, context, 0);
	}

	return expression_tree_walker(node, check_node_anyarray_walker,
								  context);
}

Datum
view_has_unknown_casts(PG_FUNCTION_ARGS)
{
	Oid			view_oid = PG_GETARG_OID(0);
	Relation 	rel = try_relation_open(view_oid, AccessShareLock, false);
	Query		*viewquery;
	bool		found;

	if (rel == NULL)
		elog(ERROR, "Could not open relation file for relation oid %u", view_oid);

	if(rel->rd_rel->relkind == RELKIND_VIEW)
	{
		viewquery = get_view_query(rel);
		found = query_tree_walker(viewquery, check_node_unknown_walker, NULL, 0);
	}
	else
		found = false;

	relation_close(rel, AccessShareLock);

	PG_RETURN_BOOL(found);
}

static bool
check_node_unknown_walker(Node *node, void *context)
{
	Assert(context == NULL);

	if (node == NULL)
		return false;

	/*
	 * Look only at FuncExpr since the GPDB special handling hack for unknown
	 * types is only applied to FuncExpr. See parse_coerce.c: coerce_type()
	 */
	if (IsA(node, FuncExpr))
	{
		FuncExpr *fe = (FuncExpr *) node;
		/*
		 * Check to see if the FuncExpr has an unknown::cstring explicit cast.
		 *
		 * If it has no such cast yet, check its arguments.
		 */
		if ((fe->funcresulttype != CSTRINGOID) || !fe->args || (list_length(fe->args) != 1) || (fe->funcformat == COERCE_IMPLICIT_CAST))
			return expression_tree_walker(node, check_node_unknown_walker, context);

		Node *head = lfirst(((List *)fe->args)->head);

		if (IsA(head, Var) && ((Var *)head)->vartype == UNKNOWNOID)
			return true;
		else
			return expression_tree_walker(node, check_node_unknown_walker, context);
	}
	else if (IsA(node, Query))
	{
		/* recurse into subselects and ctes */
		Query *query = (Query *) node;
		return query_tree_walker(query, check_node_unknown_walker, context, 0);
	}

	return expression_tree_walker(node, check_node_unknown_walker, context);
}

Datum
view_has_removed_operators(PG_FUNCTION_ARGS)
{
	Oid		  view_oid = PG_GETARG_OID(0);
	Relation  rel = try_relation_open(view_oid, AccessShareLock, false);
	Query	 *viewquery;
	bool	  found;

	if (rel == NULL)
		elog(ERROR, "Could not open relation file for relation oid %u", view_oid);

	if(rel->rd_rel->relkind == RELKIND_VIEW)
	{
		viewquery = get_view_query(rel);
		found = query_tree_walker(viewquery, check_node_removed_operators_walker, NULL, 0);
	}
	else
		found = false;

	relation_close(rel, AccessShareLock);

	PG_RETURN_BOOL(found);
}

static bool
check_node_removed_operators_walker(Node *node, void *context)
{
	Assert(context == NULL);

	if (node == NULL)
		return false;

	if (IsA(node, OpExpr))
	{
		Oid op_oid = ((OpExpr *)node)->opno;
		if (op_oid == 386) // int2vectoreq
			return true;

		return false;
	}
	else if (IsA(node, Query))
	{
		/* recurse into subselects and ctes */
		Query *query = (Query *) node;
		return query_tree_walker(query, check_node_removed_operators_walker, context, 0);
	}

	return expression_tree_walker(node, check_node_removed_operators_walker, context);
}

Datum
view_has_removed_functions(PG_FUNCTION_ARGS)
{
	Oid		  view_oid = PG_GETARG_OID(0);
	Relation  rel = try_relation_open(view_oid, AccessShareLock, false);
	Query	 *viewquery;
	bool	  found;

	if (!RelationIsValid(rel))
		elog(ERROR, "Could not open relation file for relation oid %u", view_oid);

	if(rel->rd_rel->relkind == RELKIND_VIEW)
	{
		viewquery = get_view_query(rel);
		found = query_tree_walker(viewquery, check_node_removed_functions_walker, NULL, 0);
	}
	else
		found = false;

	relation_close(rel, AccessShareLock);

	PG_RETURN_BOOL(found);
}

static bool
check_node_removed_functions_walker(Node *node, void *context)
{
	Assert(context == NULL);

	if (node == NULL)
		return false;

	if (IsA(node, FuncExpr))
	{
		Oid func_oid = ((FuncExpr *)node)->funcid;
		if (func_oid == 12512 || // gp_toolkit.__gp_get_ao_entry_from_cache
			func_oid == 12511 || // gp_toolkit.__gp_remove_ao_entry_from_cache
			func_oid == 12498 || // gp_toolkit.pg_resgroup_check_move_query
			func_oid ==  7188 || // pg_catalog.bmbeginscan
			func_oid ==  7193 || // pg_catalog.bmbuild
			func_oid ==  7011 || // pg_catalog.bmbuildempty
			func_oid ==  7194 || // pg_catalog.bmbulkdelete
			func_oid ==  7196 || // pg_catalog.bmcostestimate
			func_oid ==  7190 || // pg_catalog.bmendscan
			func_oid ==  7051 || // pg_catalog.bmgetbitmap
			func_oid ==  7050 || // pg_catalog.bmgettuple
			func_oid ==  7187 || // pg_catalog.bminsert
			func_oid ==  7191 || // pg_catalog.bmmarkpos
			func_oid ==  7197 || // pg_catalog.bmoptions
			func_oid ==  7189 || // pg_catalog.bmrescan
			func_oid ==  7192 || // pg_catalog.bmrestrpos
			func_oid ==  7195 || // pg_catalog.bmvacuumcleanup
			func_oid ==   333 || // pg_catalog.btbeginscan
			func_oid ==   338 || // pg_catalog.btbuild
			func_oid ==   328 || // pg_catalog.btbuildempty
			func_oid ==   332 || // pg_catalog.btbulkdelete
			func_oid ==  6276 || // pg_catalog.btcanreturn
			func_oid ==  1268 || // pg_catalog.btcostestimate
			func_oid ==   335 || // pg_catalog.btendscan
			func_oid ==   636 || // pg_catalog.btgetbitmap
			func_oid ==   330 || // pg_catalog.btgettuple
			func_oid ==   331 || // pg_catalog.btinsert
			func_oid ==   336 || // pg_catalog.btmarkpos
			func_oid ==  6785 || // pg_catalog.btoptions
			func_oid ==   334 || // pg_catalog.btrescan
			func_oid ==   337 || // pg_catalog.btrestrpos
			func_oid ==   972 || // pg_catalog.btvacuumcleanup
			func_oid ==  2733 || // pg_catalog.ginbeginscan
			func_oid ==  2738 || // pg_catalog.ginbuild
			func_oid ==   325 || // pg_catalog.ginbuildempty
			func_oid ==  2739 || // pg_catalog.ginbulkdelete
			func_oid ==  6741 || // pg_catalog.gincostestimate
			func_oid ==  2735 || // pg_catalog.ginendscan
			func_oid ==  2731 || // pg_catalog.gingetbitmap
			func_oid ==  2732 || // pg_catalog.gininsert
			func_oid ==  2736 || // pg_catalog.ginmarkpos
			func_oid ==  2788 || // pg_catalog.ginoptions
			func_oid ==  2734 || // pg_catalog.ginrescan
			func_oid ==  2737 || // pg_catalog.ginrestrpos
			func_oid ==  6740 || // pg_catalog.ginvacuumcleanup
			func_oid ==   777 || // pg_catalog.gistbeginscan
			func_oid ==  2579 || // pg_catalog.gist_box_compress
			func_oid ==  2580 || // pg_catalog.gist_box_decompress
			func_oid ==   782 || // pg_catalog.gistbuild
			func_oid ==   326 || // pg_catalog.gistbuildempty
			func_oid ==   776 || // pg_catalog.gistbulkdelete
			func_oid ==   772 || // pg_catalog.gistcostestimate
			func_oid ==   779 || // pg_catalog.gistendscan
			func_oid ==   638 || // pg_catalog.gistgetbitmap
			func_oid ==   774 || // pg_catalog.gistgettuple
			func_oid ==   775 || // pg_catalog.gistinsert
			func_oid ==   780 || // pg_catalog.gistmarkpos
			func_oid ==  6787 || // pg_catalog.gistoptions
			func_oid ==   778 || // pg_catalog.gistrescan
			func_oid ==   781 || // pg_catalog.gistrestrpos
			func_oid ==  2561 || // pg_catalog.gistvacuumcleanup
			func_oid ==  5044 || // pg_catalog.gp_elog
			func_oid ==  5045 || // pg_catalog.gp_elog
			func_oid ==  9999 || // pg_catalog.gp_fault_inject
			func_oid == 12531 || // pg_catalog.gp_quicklz_compress
			func_oid == 12529 || // pg_catalog.gp_quicklz_constructor
			func_oid == 12532 || // pg_catalog.gp_quicklz_decompress
			func_oid == 12530 || // pg_catalog.gp_quicklz_destructor
			func_oid == 12533 || // pg_catalog.gp_quicklz_validator
			func_oid ==  7173 || // pg_catalog.gp_update_ao_master_stats
			func_oid ==  3696 || // pg_catalog.gtsquery_decompress
			func_oid ==   443 || // pg_catalog.hashbeginscan
			func_oid ==   448 || // pg_catalog.hashbuild
			func_oid ==   327 || // pg_catalog.hashbuildempty
			func_oid ==   442 || // pg_catalog.hashbulkdelete
			func_oid ==   438 || // pg_catalog.hashcostestimate
			func_oid ==   445 || // pg_catalog.hashendscan
			func_oid ==   637 || // pg_catalog.hashgetbitmap
			func_oid ==   440 || // pg_catalog.hashgettuple
			func_oid ==   441 || // pg_catalog.hashinsert
			func_oid ==   398 || // pg_catalog.hashint2vector
			func_oid ==   446 || // pg_catalog.hashmarkpos
			func_oid ==  6786 || // pg_catalog.hashoptions
			func_oid ==   444 || // pg_catalog.hashrescan
			func_oid ==   447 || // pg_catalog.hashrestrpos
			func_oid ==   425 || // pg_catalog.hashvacuumcleanup
			func_oid ==  3556 || // pg_catalog.inet_gist_decompress
			func_oid ==   315 || // pg_catalog.int2vectoreq
			func_oid ==  7597 || // pg_catalog.numeric2point
			func_oid ==  3157 || // pg_catalog.numeric_transform
			func_oid ==  2852 || // pg_catalog.pg_current_xlog_insert_location
			func_oid ==  2849 || // pg_catalog.pg_current_xlog_location
			func_oid ==  5024 || // pg_catalog.pg_get_partition_def
			func_oid ==  5034 || // pg_catalog.pg_get_partition_def
			func_oid ==  5025 || // pg_catalog.pg_get_partition_def
			func_oid ==  5028 || // pg_catalog.pg_get_partition_rule_def
			func_oid ==  5027 || // pg_catalog.pg_get_partition_rule_def
			func_oid ==  5037 || // pg_catalog.pg_get_partition_template_def
			func_oid ==  3073 || // pg_catalog.pg_is_xlog_replay_paused
			func_oid ==  3820 || // pg_catalog.pg_last_xlog_receive_location
			func_oid ==  3821 || // pg_catalog.pg_last_xlog_replay_location
			func_oid ==  2853 || // pg_catalog.pg_stat_get_backend_waiting
			func_oid ==  7298 || // pg_catalog.pg_stat_get_backend_waiting_reason
			func_oid ==  2848 || // pg_catalog.pg_switch_xlog
			func_oid ==  2851 || // pg_catalog.pg_xlogfile_name
			func_oid ==  2850 || // pg_catalog.pg_xlogfile_name_offset
			func_oid ==  3165 || // pg_catalog.pg_xlog_location_diff
			func_oid ==  3071 || // pg_catalog.pg_xlog_replay_pause
			func_oid ==  3072 || // pg_catalog.pg_xlog_replay_resume
			func_oid ==  3877 || // pg_catalog.range_gist_compress
			func_oid ==  3878 || // pg_catalog.range_gist_decompress
			func_oid ==  4004 || // pg_catalog.spgbeginscan
			func_oid ==  4009 || // pg_catalog.spgbuild
			func_oid ==  4010 || // pg_catalog.spgbuildempty
			func_oid ==  4011 || // pg_catalog.spgbulkdelete
			func_oid ==  4032 || // pg_catalog.spgcanreturn
			func_oid ==  4013 || // pg_catalog.spgcostestimate
			func_oid ==  4006 || // pg_catalog.spgendscan
			func_oid ==  4002 || // pg_catalog.spggetbitmap
			func_oid ==  4001 || // pg_catalog.spggettuple
			func_oid ==  4003 || // pg_catalog.spginsert
			func_oid ==  4007 || // pg_catalog.spgmarkpos
			func_oid ==  4014 || // pg_catalog.spgoptions
			func_oid ==  4005 || // pg_catalog.spgrescan
			func_oid ==  4008 || // pg_catalog.spgrestrpos
			func_oid ==  4012 || // pg_catalog.spgvacuumcleanup
			func_oid ==  3917 || // pg_catalog.timestamp_transform
			func_oid ==  3944 || // pg_catalog.time_transform
			func_oid ==  3158 || // pg_catalog.varbit_transform
			func_oid ==  3097)   // pg_catalog.varchar_transform
			return true;

		return false;
	}
	else if (IsA(node, Query))
	{
		/* recurse into subselects and ctes */
		Query *query = (Query *) node;
		return query_tree_walker(query, check_node_removed_functions_walker, context, 0);
	}

	return expression_tree_walker(node, check_node_removed_functions_walker, context);
}


Datum
view_has_removed_types(PG_FUNCTION_ARGS)
{
	Oid		  view_oid = PG_GETARG_OID(0);
	Relation  rel = try_relation_open(view_oid, AccessShareLock, false);
	Query	 *viewquery;
	bool	  found;

	if (!RelationIsValid(rel))
		elog(ERROR, "Could not open relation file for relation oid %u", view_oid);

	if(rel->rd_rel->relkind == RELKIND_VIEW)
	{
		viewquery = get_view_query(rel);
		found = query_tree_walker(viewquery, check_node_removed_types_walker, NULL, 0);
	}
	else
		found = false;

	relation_close(rel, AccessShareLock);

	PG_RETURN_BOOL(found);
}

static bool
check_node_removed_types_walker(Node *node, void *context)
{
	Assert(context == NULL);

	if (node == NULL)
		return false;

	if (IsA(node, Var) || IsA(node, Const))
	{
		Oid type_oid;
		if IsA(node, Var)
			type_oid = ((Var *)node)->vartype;
		else
			type_oid = ((Const *)node)->consttype;

		if (type_oid == 12475 || // gp_toolkit.gp_size_of_partition_and_indexes_disk
			type_oid == 12366 || // gp_toolkit.__gp_user_data_tables
			type_oid ==  1023 || // pg_catalog._abstime
			type_oid ==   702 || // pg_catalog.abstime
			type_oid == 11612 || // pg_catalog.pg_partition
			type_oid == 11787 || // pg_catalog.pg_partition_columns
			type_oid == 11617 || // pg_catalog.pg_partition_encoding
			type_oid == 11613 || // pg_catalog.pg_partition_rule
			type_oid == 11783 || // pg_catalog.pg_partitions
			type_oid == 11790 || // pg_catalog.pg_partition_templates
			type_oid == 11797 || // pg_catalog.pg_stat_partition_operations
			type_oid ==  1024 || // pg_catalog._reltime
			type_oid ==   703 || // pg_catalog.reltime
			type_oid ==   210 || // pg_catalog.smgr
			type_oid ==  1025 || // pg_catalog._tinterval
			type_oid ==   704)   // pg_catalog.tinterval
			return true;

		return false;
	}
	else if (IsA(node, Query))
	{
		/* recurse into subselects and ctes */
		Query *query = (Query *) node;
		return query_tree_walker(query, check_node_removed_types_walker, context, 0);
	}

	return expression_tree_walker(node, check_node_removed_types_walker, context);
}

Datum
view_has_changed_function_signatures(PG_FUNCTION_ARGS)
{
	Oid		  view_oid = PG_GETARG_OID(0);
	Relation  rel = try_relation_open(view_oid, AccessShareLock, false);
	Query	 *viewquery;
	bool	  found;

	if (!RelationIsValid(rel))
		elog(ERROR, "Could not open relation file for relation oid %u", view_oid);

	if(rel->rd_rel->relkind == RELKIND_VIEW)
	{
		viewquery = get_view_query(rel);
		found = query_tree_walker(viewquery, check_node_changed_function_signatures_walker, NULL, 0);
	}
	else
		found = false;

	relation_close(rel, AccessShareLock);

	PG_RETURN_BOOL(found);
}

static bool
check_node_changed_function_signatures_walker(Node *node, void *context)
{
	Assert(context == NULL);

	if (node == NULL)
		return false;

	if (IsA(node, FuncExpr))
	{
		Oid func_oid = ((FuncExpr *)node)->funcid;
		if (func_oid == 12501 || // gp_toolkit.__gp_aocsseg
			func_oid == 12502 || // gp_toolkit.__gp_aocsseg_history
			func_oid == 12506 || // gp_toolkit.__gp_aoseg
			func_oid == 12500 || // gp_toolkit.__gp_aoseg_history
			func_oid ==  2335 || // pg_catalog.array_agg
			func_oid ==  2334 || // pg_catalog.array_agg_finalfn
			func_oid ==  2333 || // pg_catalog.array_agg_transfn
			func_oid ==  3484 || // pg_catalog.gin_consistent_jsonb
			func_oid ==  3487 || // pg_catalog.gin_consistent_jsonb_path
			func_oid ==  3482 || // pg_catalog.gin_extract_jsonb
			func_oid ==  3485 || // pg_catalog.gin_extract_jsonb_path
			func_oid ==  3483 || // pg_catalog.gin_extract_jsonb_query
			func_oid ==  3486 || // pg_catalog.gin_extract_jsonb_query_path
			func_oid ==  3488 || // pg_catalog.gin_triconsistent_jsonb
			func_oid ==  3489 || // pg_catalog.gin_triconsistent_jsonb_path
			func_oid ==  3921 || // pg_catalog.gin_tsquery_triconsistent
			func_oid ==  2578 || // pg_catalog.gist_box_consistent
			func_oid ==  2591 || // pg_catalog.gist_circle_consistent
			func_oid ==  2179 || // pg_catalog.gist_point_consistent
			func_oid ==  3064 || // pg_catalog.gist_point_distance
			func_oid ==  2585 || // pg_catalog.gist_poly_consistent
			func_oid ==  6036 || // pg_catalog.gp_dist_wait_status
			func_oid ==  6022 || // pg_catalog.gp_execution_segment
			func_oid ==  5035 || // pg_catalog.gp_request_fts_probe_scan
			func_oid == 11823 || // pg_catalog.gp_tablespace_segment_location
			func_oid ==  3698 || // pg_catalog.gtsquery_union
			func_oid ==  3651 || // pg_catalog.gtsvector_union
			func_oid ==  3553 || // pg_catalog.inet_gist_consistent
			func_oid ==  3554 || // pg_catalog.inet_gist_union
			func_oid ==  6225 || // pg_catalog.int4_pivot_accum
			func_oid ==  2121 || // pg_catalog.max
			func_oid ==  2137 || // pg_catalog.min
			func_oid ==  3786 || // pg_catalog.pg_create_logical_replication_slot
			func_oid ==  3779 || // pg_catalog.pg_create_physical_replication_slot
			func_oid ==  2511 || // pg_catalog.pg_cursor
			func_oid ==  3566 || // pg_catalog.pg_event_trigger_dropped_objects
			func_oid ==  3781 || // pg_catalog.pg_get_replication_slots
			func_oid ==  3839 || // pg_catalog.pg_identify_object
			func_oid ==  3445 || // pg_catalog.pg_import_system_collations
			func_oid ==  3783 || // pg_catalog.pg_logical_slot_get_binary_changes
			func_oid ==  3782 || // pg_catalog.pg_logical_slot_get_changes
			func_oid ==  3785 || // pg_catalog.pg_logical_slot_peek_binary_changes
			func_oid ==  3784 || // pg_catalog.pg_logical_slot_peek_changes
			func_oid ==  6066 || // pg_catalog.pg_resgroup_get_status
			func_oid ==  3078 || // pg_catalog.pg_sequence_parameters
			func_oid ==  2084 || // pg_catalog.pg_show_all_settings
			func_oid ==  2172 || // pg_catalog.pg_start_backup
			func_oid ==  3307 || // pg_catalog.pg_stat_file
			func_oid ==  2022 || // pg_catalog.pg_stat_get_activity
			func_oid ==  3099 || // pg_catalog.pg_stat_get_wal_senders
			func_oid ==  6226 || // pg_catalog.pivot_sum
			func_oid ==  3875 || // pg_catalog.range_gist_consistent
			func_oid ==  3876 || // pg_catalog.range_gist_union
			func_oid ==  3495 || // pg_catalog.to_regclass
			func_oid ==  3492 || // pg_catalog.to_regoper
			func_oid ==  3476 || // pg_catalog.to_regoperator
			func_oid ==  3494 || // pg_catalog.to_regproc
			func_oid ==  3479 || // pg_catalog.to_regprocedure
			func_oid ==  3493)   // pg_catalog.to_regtype
			return true;

		return false;
	}
	else if (IsA(node, Query))
	{
		/* recurse into subselects and ctes */
		Query *query = (Query *) node;
		return query_tree_walker(query, check_node_changed_function_signatures_walker, context, 0);
	}

	return expression_tree_walker(node, check_node_changed_function_signatures_walker, context);
}

/*
 * Note: We exclude columns from removed tables in this list as references to
 * removed tables are covered by the removed tables check. It is
 * impossible to make a column reference without referring to a table.
 */
static const RemovedColumnStatic removed_columns_static[] = {
	{  1255,  8 }, // pg_catalog.pg_proc.protransform
	{  1255,  9 }, // pg_catalog.pg_proc.proisagg
	{  1255, 10 }, // pg_catalog.pg_proc.proiswindow
	{  1255, 28 }, // pg_catalog.pg_proc.prodataaccess
	{  1259, 17 }, // pg_catalog.pg_class.relstorage
	{  1259, 20 }, // pg_catalog.pg_class.relhasoids
	{  1259, 21 }, // pg_catalog.pg_class.relhaspkey
	{  1260,  6 }, // pg_catalog.pg_authid.rolcatupdate
	{  2601,  2 }, // pg_catalog.pg_am.amstrategies
	{  2601,  3 }, // pg_catalog.pg_am.amsupport
	{  2601,  4 }, // pg_catalog.pg_am.amcanorder
	{  2601,  5 }, // pg_catalog.pg_am.amcanorderbyop
	{  2601,  6 }, // pg_catalog.pg_am.amcanbackward
	{  2601,  7 }, // pg_catalog.pg_am.amcanunique
	{  2601,  8 }, // pg_catalog.pg_am.amcanmulticol
	{  2601,  9 }, // pg_catalog.pg_am.amoptionalkey
	{  2601, 10 }, // pg_catalog.pg_am.amsearcharray
	{  2601, 11 }, // pg_catalog.pg_am.amsearchnulls
	{  2601, 12 }, // pg_catalog.pg_am.amstorage
	{  2601, 13 }, // pg_catalog.pg_am.amclusterable
	{  2601, 14 }, // pg_catalog.pg_am.ampredlocks
	{  2601, 15 }, // pg_catalog.pg_am.amkeytype
	{  2601, 16 }, // pg_catalog.pg_am.aminsert
	{  2601, 17 }, // pg_catalog.pg_am.ambeginscan
	{  2601, 18 }, // pg_catalog.pg_am.amgettuple
	{  2601, 19 }, // pg_catalog.pg_am.amgetbitmap
	{  2601, 20 }, // pg_catalog.pg_am.amrescan
	{  2601, 21 }, // pg_catalog.pg_am.amendscan
	{  2601, 22 }, // pg_catalog.pg_am.ammarkpos
	{  2601, 23 }, // pg_catalog.pg_am.amrestrpos
	{  2601, 24 }, // pg_catalog.pg_am.ambuild
	{  2601, 25 }, // pg_catalog.pg_am.ambuildempty
	{  2601, 26 }, // pg_catalog.pg_am.ambulkdelete
	{  2601, 27 }, // pg_catalog.pg_am.amvacuumcleanup
	{  2601, 28 }, // pg_catalog.pg_am.amcanreturn
	{  2601, 29 }, // pg_catalog.pg_am.amcostestimate
	{  2601, 30 }, // pg_catalog.pg_am.amoptions
	{  2604,  4 }, // pg_catalog.pg_attrdef.adsrc
	{  2606, 24 }, // pg_catalog.pg_constraint.consrc
	{  5006,  3 }, // pg_catalog.gp_configuration_history.desc
	{  6105,  2 }, // pg_catalog.pg_appendonly.blocksize
	{  6105,  3 }, // pg_catalog.pg_appendonly.safefswritesize
	{  6105,  4 }, // pg_catalog.pg_appendonly.compresslevel
	{  6105,  5 }, // pg_catalog.pg_appendonly.checksum
	{  6105,  6 }, // pg_catalog.pg_appendonly.compresstype
	{  6105,  7 }, // pg_catalog.pg_appendonly.columnstore
	{  6105, 10 }, // pg_catalog.pg_appendonly.blkdiridxid
	{  6105, 12 }, // pg_catalog.pg_appendonly.visimapidxid
	{ 11636,  6 }, // pg_catalog.pg_roles.rolcatupdate
	{ 11639,  5 }, // pg_catalog.pg_shadow.usecatupd
	{ 11645,  5 }, // pg_catalog.pg_user.usecatupd
	{ 11755, 15 }, // pg_catalog.pg_stat_activity.waiting
	{ 11755, 20 }, // pg_catalog.pg_stat_activity.waiting_reason
	{ 11755, 23 }, // pg_catalog.pg_stat_activity.rsgqueueduration
	{ 11758, 11 }, // pg_catalog.pg_stat_replication.sent_location
	{ 11758, 12 }, // pg_catalog.pg_stat_replication.write_location
	{ 11758, 13 }, // pg_catalog.pg_stat_replication.flush_location
	{ 11758, 14 }, // pg_catalog.pg_stat_replication.replay_location
	{ 11764, 12 }, // pg_catalog.gp_stat_replication.sent_location
	{ 11764, 13 }, // pg_catalog.gp_stat_replication.write_location
	{ 11764, 14 }, // pg_catalog.gp_stat_replication.flush_location
	{ 11764, 15 }, // pg_catalog.gp_stat_replication.replay_location
	{ 12191, 43 }, // information_schema.routines.sql_data_access
	{ 12191, 65 }, // information_schema.routines.result_cast_character_set_name
	{ 12339,  2 }, // pg_catalog.gp_distributed_xacts.distributed_id
	{ 12345,  4 }, // pg_catalog.gp_distributed_log.distributed_id
};
static const int num_removed_columns_static = sizeof(removed_columns_static) / sizeof(RemovedColumnStatic);

/*
 * gp_toolkit's oids are not static because GPDB6 uses a hack to make them look
 * like catalog tables. They are not actually protected and can be dropped and
 * recreated with different oids. Instead we pull the oids of gp_toolkit's
 * relations at the time the support function is used.
 */
static const RemovedColumnDynamic removed_columns_dynamic[] = {
	{ "__gp_user_data_tables_readable", 9 },  // 12368, gp_toolkit.__gp_user_data_tables_readable.autrelstorage
	{ "__gp_user_tables", 9 },                // 12362, gp_toolkit.__gp_user_tables.autrelstorage
	{ "gp_locks_on_resqueue", 9 },            // 12444, gp_toolkit.gp_locks_on_resqueue.lorwaiting
	{ "gp_resgroup_config", 4 },              // 12486, gp_toolkit.gp_resgroup_config.cpu_rate_limit
	{ "gp_resgroup_config", 5 },              // 12486, gp_toolkit.gp_resgroup_config.memory_limit
	{ "gp_resgroup_config", 6 },              // 12486, gp_toolkit.gp_resgroup_config.memory_shared_quota
	{ "gp_resgroup_config", 7 },              // 12486, gp_toolkit.gp_resgroup_config.memory_spill_ratio
	{ "gp_resgroup_config", 8 },              // 12486, gp_toolkit.gp_resgroup_config.memory_auditor
	{ "gp_resgroup_status", 1 },              // 12489, gp_toolkit.gp_resgroup_status.rsgname
	{ "gp_resgroup_status", 8 },              // 12489, gp_toolkit.gp_resgroup_status.cpu_usage
	{ "gp_resgroup_status", 9 },              // 12489, gp_toolkit.gp_resgroup_status.memory_usage
	{ "gp_resgroup_status_per_host",  1 },    // 12492, gp_toolkit.gp_resgroup_status_per_host.rsgname
	{ "gp_resgroup_status_per_host",  4 },    // 12492, gp_toolkit.gp_resgroup_status_per_host.cpu
	{ "gp_resgroup_status_per_host",  5 },    // 12492, gp_toolkit.gp_resgroup_status_per_host.memory_used
	{ "gp_resgroup_status_per_host",  6 },    // 12492, gp_toolkit.gp_resgroup_status_per_host.memory_available
	{ "gp_resgroup_status_per_host",  7 },    // 12492, gp_toolkit.gp_resgroup_status_per_host.memory_quota_used
	{ "gp_resgroup_status_per_host",  8 },    // 12492, gp_toolkit.gp_resgroup_status_per_host.memory_quota_available
	{ "gp_resgroup_status_per_host",  9 },    // 12492, gp_toolkit.gp_resgroup_status_per_host.memory_shared_used
	{ "gp_resgroup_status_per_host", 10 },    // 12492, gp_toolkit.gp_resgroup_status_per_host.memory_shared_available
	{ "gp_resgroup_status_per_segment",  1 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.rsgname
	{ "gp_resgroup_status_per_segment",  3 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.hostname
	{ "gp_resgroup_status_per_segment",  5 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.cpu
	{ "gp_resgroup_status_per_segment",  6 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.memory_used
	{ "gp_resgroup_status_per_segment",  7 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.memory_available
	{ "gp_resgroup_status_per_segment",  8 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.memory_quota_used
	{ "gp_resgroup_status_per_segment",  9 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.memory_quota_available
	{ "gp_resgroup_status_per_segment", 10 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.memory_shared_used
	{ "gp_resgroup_status_per_segment", 11 }, // 12495, gp_toolkit.gp_resgroup_status_per_segment.memory_shared_available
};
static const int num_removed_columns_dynamic = sizeof(removed_columns_dynamic) / sizeof(RemovedColumnDynamic);

Datum
view_has_removed_columns(PG_FUNCTION_ARGS)
{
	Oid			view_oid = PG_GETARG_OID(0);
	Relation 	rel = try_relation_open(view_oid, AccessShareLock, false);
	Query		*viewquery;
	bool		found;
	RemovedColumnsWalkerContext context;

	if (!RelationIsValid(rel))
		elog(ERROR, "Could not open relation file for relation oid %u", view_oid);

	if(rel->rd_rel->relkind == RELKIND_VIEW)
	{
		viewquery = get_view_query(rel);
		context.rtableStack = NIL;
		found = check_node_removed_columns_walker((Node *) viewquery, &context);
	}
	else
		found = false;

	relation_close(rel, AccessShareLock);

	PG_RETURN_BOOL(found);
}

static bool
check_node_removed_columns_walker(Node *node, RemovedColumnsWalkerContext *context)
{
	Assert(context != NULL);

	if (node == NULL)
		return false;

	if (IsA(node, Var))
	{
		Var * var = (Var *) node;
		List *rtable = (List *) list_nth(context->rtableStack, var->varlevelsup);
		RangeTblEntry *rte = (RangeTblEntry *) list_nth(rtable, var->varno - 1);
		Oid gp_toolkit_oid;

		for (int i = 0; i < num_removed_columns_static; i++)
		{
			if (rte->relid == removed_columns_static[i].reloid &&
				var->varattno == removed_columns_static[i].attnum)
				return true;
		}

		gp_toolkit_oid = GetSysCacheOid(NAMESPACENAME,
				CStringGetDatum("gp_toolkit"), 0, 0, 0);
		if (OidIsValid(gp_toolkit_oid))
		{
			for (int i = 0; i < num_removed_columns_dynamic; i++)
			{
				if (rte->relid == get_relname_relid(removed_columns_dynamic[i].relname, gp_toolkit_oid) &&
					var->varattno == removed_columns_dynamic[i].attnum)
					return true;
			}
		}
		return false;
	}
	else if (IsA(node, Query))
	{
		/*
		 * Recurse into (sub)queries to search for removed columns.
		 * Pass QTW_IGNORE_JOINALIASES to avoid unnecessarily recursing into a
		 * join RTE's joinaliasvars, since we already recurse into the query's
		 * jointree expression. This is sufficient to handle joins with
		 * removed columns in the ON/USING clauses, along with NATURAL JOINs.
		 */
		bool	retval;
		Query	*query = (Query *) node;
		context->rtableStack = lcons(query->rtable, context->rtableStack);
		retval = query_tree_walker(query,
								   check_node_removed_columns_walker,
								   context,
								   QTW_IGNORE_JOINALIASES);
		context->rtableStack = list_delete_first(context->rtableStack);
		return retval;
	}

	/*
	 * This ensures we look at all expressions, including entities that contain
	 * subqueries (such as CTEs and sublinks)
	 */
	return expression_tree_walker(node, check_node_removed_columns_walker, context);
}

Datum
view_has_removed_tables(PG_FUNCTION_ARGS)
{
	Oid		  view_oid = PG_GETARG_OID(0);
	Relation  rel = try_relation_open(view_oid, AccessShareLock, false);
	Query	 *viewquery;
	bool	  found;

	if (!RelationIsValid(rel))
		elog(ERROR, "Could not open relation file for relation oid %u", view_oid);

	if(rel->rd_rel->relkind == RELKIND_VIEW)
	{
		viewquery = get_view_query(rel);
		found = check_node_removed_tables_walker((Node *) viewquery, NULL);
	}
	else
		found = false;

	relation_close(rel, AccessShareLock);

	PG_RETURN_BOOL(found);
}

/* Checks for removed tables, views, and materialized views */
static bool
check_node_removed_tables_walker(Node *node, void *context)
{
	Assert(context == NULL);

	if (node == NULL)
		return false;

	if (IsA(node, RangeTblEntry))
	{
		RangeTblEntry *rte = (RangeTblEntry *) node;
		Oid rel_oid = rte->relid;
		if (rel_oid ==  5010 || // pg_catalog.pg_partition
			rel_oid ==  5011 || // pg_catalog.pg_partition_rule
			rel_oid ==  9903 || // pg_catalog.pg_partition_encoding
			rel_oid == 11782 || // pg_catalog.pg_partitions
			rel_oid == 11786 || // pg_catalog.pg_partition_columns
			rel_oid == 11789 || // pg_catalog.pg_partition_templates
			rel_oid == 11796 || // pg_catalog.pg_stat_partition_operations
			rel_oid == 12365 || // gp_toolkit.__gp_user_data_tables
			rel_oid == 12474 )  // gp_toolkit.gp_size_of_partition_and_indexes_disk
			return true;

		return false;
	}

	else if(IsA(node, Query))
	{
		/* Recurse into (sub)queries to look for removed tables. */
		return query_tree_walker((Query *) node,
								 check_node_removed_tables_walker,
								 NULL,
								 QTW_EXAMINE_RTES);
	}

	return expression_tree_walker(node, check_node_removed_tables_walker, context);
}
