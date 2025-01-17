/*-------------------------------------------------------------------------
 *
 * gp_check_functions.c
 *	  GPDB helper functions for checking various system fact/status.
 *
 *
 * Copyright (c) 2022-Present VMware Software, Inc.
 *
 *
 *-------------------------------------------------------------------------
 */

#include "postgres.h"

#include "fmgr.h"
#include "funcapi.h"

#include "access/aosegfiles.h"
#include "access/aocssegfiles.h"
#include "access/heapam.h"
#include "access/relscan.h"
#include "access/xact.h"
#include "catalog/catalog.h"
#include "cdb/cdbvars.h"
#include "utils/builtins.h"
#include "utils/snapmgr.h"

#include "cdb/cdbvars.h"
#include "cdb/cdbutil.h"
#include "utils/datetime.h"
#include "utils/resgroup.h"
#include "utils/resource_manager.h"

Datum get_tablespace_version_directory_name(PG_FUNCTION_ARGS);
Datum gp_resgroup_get_bypassed_sessions(PG_FUNCTION_ARGS);

PG_MODULE_MAGIC;
PG_FUNCTION_INFO_V1(get_tablespace_version_directory_name);
PG_FUNCTION_INFO_V1(gp_seg_all_summary);
PG_FUNCTION_INFO_V1(gp_resgroup_get_bypassed_sessions);

/*
 * get the GPDB-specific directory name for user tablespace
 */
Datum
get_tablespace_version_directory_name(PG_FUNCTION_ARGS)
{
	PG_RETURN_TEXT_P(CStringGetTextDatum(GP_TABLESPACE_VERSION_DIRECTORY));
}

/*
 * Function to get both aoseg and aocsseg info for ALL ao/co tables.
 *
 * Different than the gp_aoseg_all/gp_aocsseg_all UDFs, we do not print per-seg
 * info. We summarize all segs for each table (if AO) or each column (for CO)
 * and print the summary numbers.
 * 
 * Note: we take summations of all segfiles for tupcount, varblockcount, eof, 
 * eof_uncompressed and modcount. We assume formatversion is the same for all segfiles.
 */
Datum
gp_seg_all_summary(PG_FUNCTION_ARGS)
{
	MemoryContext 		oldcontext;

	typedef struct Context
	{
		List 			*rels;
		Oid 			relid;
		/* TRUE means AO table. FALSE means CO table. */
		bool			isAo;

		/* per-seg info array */
		union
		{
			struct FileSegInfo **aoSegfileArray;
			struct AOCSFileSegInfo **aocsSegfileArray;
		} segFiles;

		/*
		 * For an ao_row table, 'summary' contains the sums of the following
		 * metadata, across all segment files.
		 *
		 * For an ao_column table, 'summary' contains the sums of the following
		 * metadata, across all segment files, *for the current column*.
		 */
		struct {
			int64 	total_tupcount;
			int64 	varblockcount;
			int64 	eof;
			int64 	eof_uncompressed;
			int64 	modcount;
		} summary;

		/* every seg in a table has the same format version */
		int16 		formatversion;

		int			totalSegFiles;
		int 		numColGroups;

		/* below is only for ao_column */
		int			columnNum; /* -1 for ao_row tables */
	} Context;

	FuncCallContext *funcctx;
	Context    *context;

	if (SRF_IS_FIRSTCALL())
	{
		TupleDesc		tupdesc;
		MemoryContext	oldcontext;
		Relation 		classRel;
		HeapScanDesc 	classScan;
		HeapTuple 		classTup;

		/* create a function context for cross-call persistence */
		funcctx = SRF_FIRSTCALL_INIT();

		/*
		 * switch to memory context appropriate for multiple function calls
		 */
		oldcontext = MemoryContextSwitchTo(funcctx->multi_call_memory_ctx);

		/* build tupdesc for result tuples */
		tupdesc = CreateTemplateTupleDesc(9, false);
		TupleDescInitEntry(tupdesc, (AttrNumber) 1, "relid",
						   OIDOID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 2, "segment_id",
						   INT4OID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 3, "column_num",
						   INT2OID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 4, "tupcount",
						   INT8OID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 5, "varblockcount",
						   INT8OID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 6, "eof",
						   INT8OID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 7, "eof_uncompressed",
						   INT8OID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 8, "modcount",
						   INT8OID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 9, "formatversion",
						   INT2OID, -1, 0);

		funcctx->tuple_desc = BlessTupleDesc(tupdesc);

		context = (Context *) palloc0(sizeof(Context));
		funcctx->user_fctx = (void *) context;

		/* Scan pg_class and add both AO and CO tables to the relation list. */
		classRel = heap_open(RelationRelationId, AccessShareLock);
		classScan = heap_beginscan_catalog(classRel, 0, NULL);

		while ((classTup = heap_getnext(classScan, ForwardScanDirection)) != NULL)
		{
			Form_pg_class 	classForm = (Form_pg_class) GETSTRUCT(classTup);

			if (!relstorage_is_ao(classForm->relstorage))
				continue;

			context->rels = lappend_oid(context->rels, HeapTupleGetOid(classTup));
		}

		heap_endscan(classScan);
		heap_close(classRel, AccessShareLock);

		MemoryContextSwitchTo(oldcontext);
	}

	funcctx = SRF_PERCALL_SETUP();
	context = (Context *) funcctx->user_fctx;

	oldcontext = MemoryContextSwitchTo(funcctx->multi_call_memory_ctx);

	/*
	 * If we are just started, or we are done with the current table,
	 * open a new one.
	 */
	while (context->rels && context->totalSegFiles == 0)
	{
		Relation 		rel;

		/* pop and open the first in the relation list */
		context->relid = lfirst_oid(list_head(context->rels));
		context->rels = list_delete_first(context->rels);

		/*
		 * Try open the table, don't throw error if the table does not exist
		 * anymore (it could have been dropped after we collected the rels list.
		 */
		rel = try_heap_open(context->relid, AccessShareLock, true/*no wait*/);
		if (!rel)
			continue;

		context->isAo = RelationIsAoRows(rel);

		/* Fill seg and column info. */
		if (context->isAo)
		{
			/* For ao_row table, there's just one column group. */
			context->numColGroups = 1;

			context->segFiles.aoSegfileArray = GetAllFileSegInfo(rel,
																GetLatestSnapshot(),
																&context->totalSegFiles);
			if (context->totalSegFiles == 0)
			{
				/* no segfiles? move on to next table */
				heap_close(rel, AccessShareLock);
				continue;
			}
		}
		else
		{
			context->numColGroups = rel->rd_rel->relnatts;

			context->segFiles.aocsSegfileArray = GetAllAOCSFileSegInfo(rel,
																GetLatestSnapshot(),
																&context->totalSegFiles);
			if (context->totalSegFiles == 0)
			{
				/* no segfiles? move on to next table */
				heap_close(rel, AccessShareLock);
				continue;
			}
		}

		/* Iteration position. */
		context->columnNum = 0;

		funcctx->user_fctx = (void *) context;

		heap_close(rel, AccessShareLock);

		/*
		 * Sum all segs entries. Cleanup previous summary first.
		 */
		MemSet(&context->summary, 0, sizeof(context->summary)); 

		/* format for any seg should be the same */
		if (context->isAo)
			context->formatversion = Int16GetDatum(context->segFiles.aoSegfileArray[0]->formatversion);
		else
			context->formatversion = Int16GetDatum(context->segFiles.aocsSegfileArray[0]->formatversion);

		for (int i = 0; i < context->totalSegFiles; i++)
		{
			if (context->isAo)
			{
				context->summary.total_tupcount += context->segFiles.aoSegfileArray[i]->total_tupcount;
				context->summary.eof += context->segFiles.aoSegfileArray[i]->eof;
				context->summary.eof_uncompressed += context->segFiles.aoSegfileArray[i]->eof_uncompressed;
				context->summary.modcount += context->segFiles.aoSegfileArray[i]->modcount;
				context->summary.varblockcount += context->segFiles.aoSegfileArray[i]->varblockcount;
			}
			else
			{
				context->summary.total_tupcount += context->segFiles.aocsSegfileArray[i]->total_tupcount;
				context->summary.modcount += context->segFiles.aocsSegfileArray[i]->modcount;
				context->summary.varblockcount = -1; /* aocsseg does not have varblockcount info */
				/*
				 * For eof/eof_uncompressed: they need to be retrieved from
				 * vpinfo. We do that in the next phase.
				 */
			}
		}
	}

	MemoryContextSwitchTo(oldcontext);

	/* We have pending seg to return. Return it. */
	if (context->columnNum < context->numColGroups && context->totalSegFiles > 0)
	{
		Datum		values[9];
		bool		nulls[9];
		HeapTuple	tuple;
		Datum		result;

		/*
		 * Form tuple with appropriate data.
		 */
		MemSet(values, 0, sizeof(values));
		MemSet(nulls, false, sizeof(nulls));

		/* Sum CO table's eof/eof_uncompressed info. */
		if (!context->isAo)
		{
			context->summary.eof = 0;
			context->summary.eof_uncompressed = 0;
			for (int i = 0; i < context->totalSegFiles; i++)
			{
				AOCSVPInfoEntry *entry;

				/*
				 * AWAITING_DROP segments might be missing information for some
				 * (newly-added) columns. Ignore those segments.
				 */
				if (context->columnNum < context->segFiles.aocsSegfileArray[i]->vpinfo.nEntry)
				{
					entry = getAOCSVPEntry(context->segFiles.aocsSegfileArray[i], context->columnNum);
					context->summary.eof += entry->eof;
					context->summary.eof_uncompressed += entry->eof_uncompressed;
				}
			}
		}

		values[0] = Int32GetDatum(context->relid);
		values[1] = Int32GetDatum(GpIdentity.segindex);
		values[2] = Int16GetDatum(context->columnNum);
		values[3] = Int64GetDatum(context->summary.total_tupcount);
		values[4] = Int64GetDatum(context->summary.varblockcount);
		values[5] = Int64GetDatum(context->summary.eof);
		values[6] = Int64GetDatum(context->summary.eof_uncompressed);
		values[7] = Int64GetDatum(context->summary.modcount);
		values[8] = Int16GetDatum(context->formatversion);

		tuple = heap_form_tuple(funcctx->tuple_desc, values, nulls);
		result = HeapTupleGetDatum(tuple);

		/*
		 * For AO table, we are done with this table.
		 * For CO table, we will need to move to the next column if there's one.
		 *
		 * If we are done, cleanup the seg file array.
		 */
		if (context->isAo)
		{
			FreeAllSegFileInfo(context->segFiles.aoSegfileArray, context->totalSegFiles);
			pfree(context->segFiles.aoSegfileArray);
			context->segFiles.aoSegfileArray = NULL;
			context->totalSegFiles = 0;
		}
		else if (++context->columnNum >= context->numColGroups)
		{
			FreeAllAOCSSegFileInfo(context->segFiles.aocsSegfileArray, context->totalSegFiles);
			pfree(context->segFiles.aocsSegfileArray);
			context->segFiles.aocsSegfileArray = NULL;
			context->totalSegFiles = 0;
		}

		SRF_RETURN_NEXT(funcctx, result);
	}

	SRF_RETURN_DONE(funcctx);

}

Datum
gp_resgroup_get_bypassed_sessions(PG_FUNCTION_ARGS)
{
	FuncCallContext *funcctx;
	PgBackendStatus *ctx;

	if (SRF_IS_FIRSTCALL())
	{
		int nattr = 2;
		int	num_backends = pgstat_fetch_stat_numbackends();
		int	curr_backend;
		MemoryContext oldContext;
		TupleDesc tupdesc;

		funcctx = SRF_FIRSTCALL_INIT();
		if (!IsResGroupActivated())
		{
			SRF_RETURN_DONE(funcctx);
		}

		oldContext = MemoryContextSwitchTo(funcctx->multi_call_memory_ctx);

		tupdesc = CreateTemplateTupleDesc(nattr, false);
		TupleDescInitEntry(tupdesc, (AttrNumber) 1, "sess_id", INT4OID, -1, 0);
		TupleDescInitEntry(tupdesc, (AttrNumber) 2, "rsgid", OIDOID, -1, 0);

		funcctx->tuple_desc = BlessTupleDesc(tupdesc);
		funcctx->user_fctx = palloc(sizeof(PgBackendStatus) * num_backends);
		ctx = (PgBackendStatus *) funcctx->user_fctx;

		for (curr_backend = 1; curr_backend <= num_backends; curr_backend++)
		{
			PgBackendStatus *beentry = pgstat_fetch_stat_beentry(curr_backend);

			if (beentry == NULL || !beentry->st_rsg_bypass)
				continue;

			ctx[funcctx->max_calls++] = *beentry;
		}

		MemoryContextSwitchTo(oldContext);
	}

	/* stuff done on every call of the function */
	funcctx = SRF_PERCALL_SETUP();
	ctx = (PgBackendStatus *) funcctx->user_fctx;

	if (funcctx->call_cntr < funcctx->max_calls)
	{
		/* for each row */
		Datum		values[2];
		bool		nulls[2];
		HeapTuple	tuple;
		PgBackendStatus beentry = ctx[funcctx->call_cntr];

		MemSet(values, 0, sizeof(values));
		MemSet(nulls, 0, sizeof(nulls));

		values[0] = ObjectIdGetDatum(beentry.st_session_id);
		values[1] = ObjectIdGetDatum(beentry.st_rsgid);

		tuple = heap_form_tuple(funcctx->tuple_desc, values, nulls);

		SRF_RETURN_NEXT(funcctx, HeapTupleGetDatum(tuple));
	}
	else
	{
		/* nothing left */
		SRF_RETURN_DONE(funcctx);
	}
}