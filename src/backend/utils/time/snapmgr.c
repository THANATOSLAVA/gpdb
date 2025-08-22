/*-------------------------------------------------------------------------
 *
 * snapmgr.c
 *		PostgreSQL snapshot manager
 *
 * We keep track of snapshots in two ways: those "registered" by resowner.c,
 * and the "active snapshot" stack.  All snapshots in either of them live in
 * persistent memory.  When a snapshot is no longer in any of these lists
 * (tracked by separate refcounts on each snapshot), its memory can be freed.
 *
 * The FirstXactSnapshot, if any, is treated a bit specially: we increment its
 * regd_count and count it in RegisteredSnapshots, but this reference is not
 * tracked by a resource owner. We used to use the TopTransactionResourceOwner
 * to track this snapshot reference, but that introduces logical circularity
 * and thus makes it impossible to clean up in a sane fashion.  It's better to
 * handle this reference as an internally-tracked registration, so that this
 * module is entirely lower-level than ResourceOwners.
 *
 * Likewise, any snapshots that have been exported by pg_export_snapshot
 * have regd_count = 1 and are counted in RegisteredSnapshots, but are not
 * tracked by any resource owner.
 *
 * Likewise, the CatalogSnapshot is counted in RegisteredSnapshots when it
 * is valid, but is not tracked by any resource owner.
 *
 * The same is true for historic snapshots used during logical decoding,
 * their lifetime is managed separately (as they live longer than one xact.c
 * transaction).
 *
 * These arrangements let us reset MyPgXact->xmin when there are no snapshots
 * referenced by this transaction, and advance it when the one with oldest
 * Xmin is no longer referenced.  For simplicity however, only registered
 * snapshots not active snapshots participate in tracking which one is oldest;
 * we don't try to change MyPgXact->xmin except when the active-snapshot
 * stack is empty.
 *
 *
 * Portions Copyright (c) 1996-2014, PostgreSQL Global Development Group
 * Portions Copyright (c) 1994, Regents of the University of California
 *
 * IDENTIFICATION
 *	  src/backend/utils/time/snapmgr.c
 *
 *-------------------------------------------------------------------------
 */
#include "postgres.h"

#include <sys/stat.h>
#include <unistd.h>

#include "access/transam.h"
#include "access/xact.h"
#include "miscadmin.h"
#include "storage/predicate.h"
#include "storage/proc.h"
#include "storage/procarray.h"
#include "storage/sinval.h"
#include "storage/sinvaladt.h"
#include "utils/builtins.h"
#include "utils/memutils.h"
#include "utils/resowner_private.h"
#include "utils/snapmgr.h"
#include "utils/syscache.h"
#include "utils/tqual.h"
#include "utils/faultinjector.h"

#include "cdb/cdbdisp_query.h"
#include "cdb/cdbdispatchresult.h"
#include "cdb/cdbtm.h"
#include "cdb/cdbvars.h"
#include "utils/guc.h"


/*
 * CurrentSnapshot points to the only snapshot taken in transaction-snapshot
 * mode, and to the latest one taken in a read-committed transaction.
 * SecondarySnapshot is a snapshot that's always up-to-date as of the current
 * instant, even in transaction-snapshot mode.  It should only be used for
 * special-purpose code (say, RI checking.)  CatalogSnapshot points to an
 * MVCC snapshot intended to be used for catalog scans; we must invalidate it
 * whenever a system catalog change occurs.
 *
 * These SnapshotData structs are static to simplify memory allocation
 * (see the hack in GetSnapshotData to avoid repeated malloc/free).
 */
static SnapshotData CurrentSnapshotData = {HeapTupleSatisfiesMVCC};
static SnapshotData SecondarySnapshotData = {HeapTupleSatisfiesMVCC};
SnapshotData CatalogSnapshotData = {HeapTupleSatisfiesMVCC};

/* Pointers to valid snapshots */
static Snapshot CurrentSnapshot = NULL;
static Snapshot SecondarySnapshot = NULL;
static Snapshot CatalogSnapshot = NULL;
static Snapshot HistoricSnapshot = NULL;
static Snapshot CachedRpSnapshot = NULL;

/*
 * These are updated by GetSnapshotData.  We initialize them this way
 * for the convenience of TransactionIdIsInProgress: even in bootstrap
 * mode, we don't want it to say that BootstrapTransactionId is in progress.
 *
 * RecentGlobalXmin and RecentGlobalDataXmin are initialized to
 * InvalidTransactionId, to ensure that no one tries to use a stale
 * value. Readers should ensure that it has been set to something else
 * before using it.
 */
TransactionId TransactionXmin = FirstNormalTransactionId;
TransactionId RecentXmin = FirstNormalTransactionId;
TransactionId RecentGlobalXmin = InvalidTransactionId;
TransactionId RecentGlobalDataXmin = InvalidTransactionId;

/* (table, ctid) => (cmin, cmax) mapping during timetravel */
static HTAB *tuplecid_data = NULL;

/*
 * Elements of the active snapshot stack.
 *
 * Each element here accounts for exactly one active_count on SnapshotData.
 *
 * NB: the code assumes that elements in this list are in non-increasing
 * order of as_level; also, the list must be NULL-terminated.
 */
typedef struct ActiveSnapshotElt
{
	Snapshot	as_snap;
	int			as_level;
	struct ActiveSnapshotElt *as_next;
} ActiveSnapshotElt;

/* Top of the stack of active snapshots */
static ActiveSnapshotElt *ActiveSnapshot = NULL;

/*
 * How many snapshots is resowner.c tracking for us?
 *
 * Note: for now, a simple counter is enough.  However, if we ever want to be
 * smarter about advancing our MyPgXact->xmin we will need to be more
 * sophisticated about this, perhaps keeping our own list of snapshots.
 */
static int	RegisteredSnapshots = 0;

/* first GetTransactionSnapshot call in a transaction? */
bool		FirstSnapshotSet = false;

/*
 * Remember the serializable transaction snapshot, if any.  We cannot trust
 * FirstSnapshotSet in combination with IsolationUsesXactSnapshot(), because
 * GUC may be reset before us, changing the value of IsolationUsesXactSnapshot.
 */
static Snapshot FirstXactSnapshot = NULL;

/* Define pathname of exported-snapshot files */
#define SNAPSHOT_EXPORT_DIR "pg_snapshots"

/* Structure holding info about exported snapshot. */
typedef struct ExportedSnapshot
{
	char *snapfile;
	Snapshot snapshot;
} ExportedSnapshot;

/* Current xact's exported snapshots (a list of ExportedSnapshot structs) */
static List *exportedSnapshots = NIL;


static Snapshot CopySnapshot(Snapshot snapshot, bool topLevelContext);
static void FreeSnapshot(Snapshot snapshot);
static void SnapshotResetXmin(void);


/*
 * GPDB: get the snapshot based on restore point settings.
 *
 * Upon successful retrieval of a restore point based snapshot, set CurrentSnapshot
 * to that snapshot and return it. Otherwise, return InvalidSnapshot.
 */
static Snapshot GetRestorePointBasedSnapshot(void)
{
	RestorePointInfo 		rp;
	char 				rpname[MAXFNAMELEN];
	char 				snapshotname[MAXRPSNAPSHOTNAMELEN];
	bool 				found;

	/* Irrelevant if I'm not a hot standby using the restore point snapshot mode. */
	if (!IS_RESTOREPOINT_HOT_STANDBY_BACKEND())
		return InvalidSnapshot;

	/* Irrelevant for single-node mode, such as utility or maintenance mode (mostly just for tests). */
	if (Gp_role == GP_ROLE_UTILITY || gp_maintenance_mode)
		return InvalidSnapshot;

	/* Skip if we are creating fresh snapshot when replaying a new restore point. */
	if (DistributedTransactionContext == DTX_CONTEXT_CREATE_RP_SNAPSHOT)
		return InvalidSnapshot;

	/* Skip if we already set one snapshot in the current transaction. */
	if (FirstSnapshotSet)
		return CurrentSnapshot;

	/* Throw an error if isolation level is not repeatable read */
	if (!IsolationUsesXactSnapshot() && IS_RESTOREPOINT_HOT_STANDBY_BACKEND())
	{
		ereport(ERROR,
				(errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
						errmsg("restorepoint snapshot mode requires an isolation level of REPEATABLE READ"),
						errhint("Consider setting default_transaction_isolation to 'REPEATABLE READ' cluster wide.")));
	}

	/*
	 * Now get the restore point name.
	 * For QD, it is specified by GUC.
	 * For QE, it is passed via the DtxContextInfo dispatched from QD, if restore point snapshot mode is effective.
	 */
	MemSet(rpname, 0, MAXFNAMELEN);
	if (IS_HOT_STANDBY_QD())
	{
		if (!gp_hot_standby_snapshot_restore_point_name)
		{
			ereport(ERROR,
						(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
						errmsg("gp_hot_standby_snapshot_restore_point_name is not set"),
						errhint("This hot standby server is under \'restorepoint\' snapshot mode. "
							"To use the hot standby feature, create a restore point on primary "
							"coordinator using gp_create_restore_point, and set "
							"gp_hot_standby_snapshot_restore_point_name on the standby accordingly."
							"\nUse \'inconsistent\' snapshot mode only if there is no write "
							"activity on primary. Otherwise, the query results on hot standby might be inconsistent.")));
		}
		else
			strncpy(rpname, gp_hot_standby_snapshot_restore_point_name, MAXFNAMELEN);
	}
	else if (IS_HOT_STANDBY_QE())
	{
		if (QEDtxContextInfo.gpSnapshotMode != GP_SNAPSHOT_MODE_RESTOREPOINT)
			return InvalidSnapshot;
		strncpy(rpname, QEDtxContextInfo.gpSnapshotInfo.rpname, MAXFNAMELEN);
	}

	/* Now find the restore point hash entry, return the cached snapshot
	 * if it exists, else import the snapshot.
	 */
	LWLockAcquire(RestorePointSnapshotHashLock, LW_SHARED);
	rp = hash_search(RestorePointSnapshotHash, rpname, HASH_FIND, &found);
	if (!found)
		ereport(ERROR,
					(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
					errmsg("cannot find snapshot to use for restore point \"%s\"",
								rpname),
					errdetail("The restore point does not exist or the corresponding snapshot has been invalidated."),
					errhint("Please%s create a new one on primary coordinator using gp_create_restore_point. ",
							hash_get_num_entries(RestorePointSnapshotHash) < gp_max_restore_point_snapshots ? "" :
								" increase gp_max_restore_point_snapshots and")));

	/*
	 * Return the cached snapshot if it exists and gp_hot_standby_snapshot_restore_point_name
	 * has not been updated since it was last cached. The cached snapshot can be reused across
	 * multiple transactions until gp_hot_standby_snapshot_restore_point_name is modified.
	 */
	if (CachedRpSnapshot != NULL &&
		strcmp(CachedRpSnapshot->gpSnapshotInfo.rpname, rpname) == 0)
	{
		FirstSnapshotSet = true;
		CurrentSnapshot = CachedRpSnapshot;
		LWLockRelease(RestorePointSnapshotHashLock);

		/*
		 * Currently, we only support repeatable-read isolation level when using 
		 * restore point mode. In repeatable-read, the first snapshot must live
		 * until the end of xact, so we must make a copy of it and register it.
		 * If we are instead using a fresh new imported snapshot, this would be
		 * done in SetTransactionSnapshot().
		 */
		Assert(IsolationUsesXactSnapshot() && !IsolationIsSerializable());
		/* Make a saved copy */
		CurrentSnapshot = CopySnapshot(CurrentSnapshot, false);
		FirstXactSnapshot = CurrentSnapshot;
		/* Mark it as "registered" in FirstXactSnapshot */
		FirstXactSnapshot->regd_count++;
		RegisteredSnapshots++;

		return CurrentSnapshot;
	}

	RpSnapshotFileName(snapshotname, rpname);
	ImportSnapshot(snapshotname);
	LWLockRelease(RestorePointSnapshotHashLock);
	FirstSnapshotSet = true;

	/* Populate restore point name for both QD and QE */
	StrNCpy(CurrentSnapshot->gpSnapshotInfo.rpname, rpname, MAXFNAMELEN);
	CurrentSnapshot->gpSnapshotMode = GP_SNAPSHOT_MODE_RESTOREPOINT;

	/*
	 * Cache the snapshot to avoid importing until new restore point.
	 * Free memory of old CachedRpSnapshot before assigning it a new value.
	 */
	if (CachedRpSnapshot)
		pfree(CachedRpSnapshot);
	CachedRpSnapshot = CopySnapshot(CurrentSnapshot, true);

	return CurrentSnapshot;
}

/*
 * GetTransactionSnapshot
 *		Get the appropriate snapshot for a new query in a transaction.
 *
 * Note that the return value may point at static storage that will be modified
 * by future calls and by CommandCounterIncrement().  Callers should call
 * RegisterSnapshot or PushActiveSnapshot on the returned snap if it is to be
 * used very long.
 */
Snapshot
GetTransactionSnapshot(void)
{
	/*
	 * Return historic snapshot if doing logical decoding. We'll never need a
	 * non-historic transaction snapshot in this (sub-)transaction, so there's
	 * no need to be careful to set one up for later calls to
	 * GetTransactionSnapshot().
	 */
	if (HistoricSnapshotActive())
	{
		Assert(!FirstSnapshotSet);
		return HistoricSnapshot;
	}

	/* GPDB: check restore point based snapshot. No-op if it doesn't apply. */
	if (GetRestorePointBasedSnapshot() != InvalidSnapshot)
		return CurrentSnapshot;

	/* First call in transaction? */
	if (!FirstSnapshotSet)
	{
		/*
		 * Don't allow catalog snapshot to be older than xact snapshot.  Must
		 * do this first to allow the following Assert to succeed.
		 */
		InvalidateCatalogSnapshot();

		Assert(RegisteredSnapshots == 0);
		Assert(FirstXactSnapshot == NULL);

		/*
		 * In transaction-snapshot mode, the first snapshot must live until
		 * end of xact regardless of what the caller does with it, so we must
		 * make a copy of it rather than returning CurrentSnapshotData
		 * directly.  Furthermore, if we're running in serializable mode,
		 * predicate.c needs to wrap the snapshot fetch in its own processing.
		 */
		if (IsolationUsesXactSnapshot())
		{
			/* First, create the snapshot in CurrentSnapshotData */
			if (IsolationIsSerializable())
				CurrentSnapshot = GetSerializableTransactionSnapshot(&CurrentSnapshotData);
			else
				CurrentSnapshot = GetSnapshotData(&CurrentSnapshotData, DistributedTransactionContext);
			/* Make a saved copy */
			CurrentSnapshot = CopySnapshot(CurrentSnapshot, false);
			FirstXactSnapshot = CurrentSnapshot;
			/* Mark it as "registered" in FirstXactSnapshot */
			FirstXactSnapshot->regd_count++;
			RegisteredSnapshots++;
		}
		else
			CurrentSnapshot = GetSnapshotData(&CurrentSnapshotData, DistributedTransactionContext);

		FirstSnapshotSet = true;
		return CurrentSnapshot;
	}

	if (IsolationUsesXactSnapshot())
	{
		elogif(Debug_print_snapshot_dtm, LOG,
			   "[Distributed Snapshot #%u] *Serializable* (gxid = %u, '%s')",
			   CurrentSnapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.distribSnapshotId,
			   getDistributedTransactionId(),
			   DtxContextToString(DistributedTransactionContext));

		// GPDB_91_MERGE_FIXME: the name of UpdateSerializableCommandId is a bit
		// wrong, now that SERIALIZABLE and REPEATABLE READ are not the same.
		// From comparison, the if-check above was changed from checking
		// IsXactIsoLevelSerializable to IsolationUsesXactSnapshot()
		UpdateSerializableCommandId(CurrentSnapshot->curcid);

		return CurrentSnapshot;
	}

	/* Don't allow catalog snapshot to be older than xact snapshot. */
	InvalidateCatalogSnapshot();

	CurrentSnapshot = GetSnapshotData(&CurrentSnapshotData, DistributedTransactionContext);

	elogif(Debug_print_snapshot_dtm, LOG,
		   "[Distributed Snapshot #%u] (gxid = %u, '%s')",
		   CurrentSnapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.distribSnapshotId,
		   getDistributedTransactionId(),
		   DtxContextToString(DistributedTransactionContext));

	return CurrentSnapshot;
}

/*
 * GetLatestSnapshot
 *		Get a snapshot that is up-to-date as of the current instant,
 *		even if we are executing in transaction-snapshot mode.
 */
Snapshot
GetLatestSnapshot(void)
{
	DtxContext               dtxctx;
	/*
	 * So far there are no cases requiring support for GetLatestSnapshot()
	 * during logical decoding, but it wouldn't be hard to add if required.
	 */
	Assert(!HistoricSnapshotActive());

	/* If first call in transaction, go ahead and set the xact snapshot */
	if (!FirstSnapshotSet)
		return GetTransactionSnapshot();

	/*
	 * Greenplum specific behavior
	 * On QEs, we cannot create a latest global snapshot. However, this function
	 * is called mainly in executor, for example some alter table statements that
	 * need to rewrite a new heap will invoke this and scan the old heap via the
	 * latest snapshot. But distributed snapshot can only be created in QD, and
	 * QEs can only set the distributed snapshot from QD through Dispatch. So
	 * we always return the latest local snapshot in this function when in QD.
	 * Sometimes in QD we have to get latest snapshot with distributed snapshot
	 * and then dispatch it to QEs, a typical example is ATExecExpandTableCTAS.
	 * ATExecExpandTableCTAS and ATExecSetDistributedBy functions are implemented
	 * as:nn
	 *   1. build a query CTAS that scan the old table into a new table in QD
	 *   2. ExecutorStart, ExecutorRun, ExecutorEnd the above query
	 * So they have to use the latest snapshot to scan the old table no matter
	 * what is the isolation level of the transaction.
	 *
	 * See github issue: https://github.com/greenplum-db/gpdb/issues/10216
	 */
	dtxctx = Gp_role == GP_ROLE_DISPATCH ? DistributedTransactionContext : DTX_CONTEXT_LOCAL_ONLY;
	SecondarySnapshot = GetSnapshotData(&SecondarySnapshotData, dtxctx);

	return SecondarySnapshot;
}

/*
 * GetCatalogSnapshot
 *		Get a snapshot that is sufficiently up-to-date for scan of the
 *		system catalog with the specified OID.
 */
Snapshot
GetCatalogSnapshot(Oid relid)
{
	/*
	 * Return historic snapshot while we're doing logical decoding, so we can
	 * see the appropriate state of the catalog.
	 *
	 * This is the primary reason for needing to reset the system caches after
	 * finishing decoding.
	 */
	if (HistoricSnapshotActive())
		return HistoricSnapshot;

	return GetNonHistoricCatalogSnapshot(relid, DTX_CONTEXT_LOCAL_ONLY);
}

/*
 * GetNonHistoricCatalogSnapshot
 *		Get a snapshot that is sufficiently up-to-date for scan of the system
 *		catalog with the specified OID, even while historic snapshots are set
 *		up.
 */
Snapshot
GetNonHistoricCatalogSnapshot(Oid relid, DtxContext distributedTransactionContext)
{
	/*
	 * If the caller is trying to scan a relation that has no syscache, no
	 * catcache invalidations will be sent when it is updated.  For a a few
	 * key relations, snapshot invalidations are sent instead.  If we're
	 * trying to scan a relation for which neither catcache nor snapshot
	 * invalidations are sent, we must refresh the snapshot every time.
	 */
	if (CatalogSnapshot &&
		!RelationInvalidatesSnapshotsOnly(relid) &&
		!RelationHasSysCache(relid))
		InvalidateCatalogSnapshot();

	if (CatalogSnapshot == NULL)
	{
		/* Get new snapshot. */
		CatalogSnapshot = GetSnapshotData(
			&CatalogSnapshotData,
			distributedTransactionContext);

		/*
		 * Make sure the catalog snapshot will be accounted for in decisions
		 * about advancing PGXACT->xmin.  We could apply RegisterSnapshot, but
		 * that would result in making a physical copy, which is overkill; and
		 * it would also create a dependency on some resource owner, which we
		 * do not want for reasons explained at the head of this file. Instead
		 * just count it in RegisteredSnapshots. This has to be reversed in
		 * InvalidateCatalogSnapshot, of course.
		 */
		RegisteredSnapshots++;
	}

	return CatalogSnapshot;
}

/*
 * InvalidateCatalogSnapshot
 *		Mark the current catalog snapshot, if any, as invalid
 *
 * We could change this API to allow the caller to provide more fine-grained
 * invalidation details, so that a change to relation A wouldn't prevent us
 * from using our cached snapshot to scan relation B, but so far there's no
 * evidence that the CPU cycles we spent tracking such fine details would be
 * well-spent.
 */
void
InvalidateCatalogSnapshot(void)
{
	if (CatalogSnapshot)
	{
		Assert(RegisteredSnapshots > 0);
		RegisteredSnapshots--;
		CatalogSnapshot = NULL;
		SnapshotResetXmin();
	}
}

/*
 * InvalidateCatalogSnapshotConditionally
 *		Drop catalog snapshot if it's the only one we have
 *
 * This is called when we are about to wait for client input, so we don't
 * want to continue holding the catalog snapshot if it might mean that the
 * global xmin horizon can't advance.  However, if there are other snapshots
 * still active or registered, the catalog snapshot isn't likely to be the
 * oldest one, so we might as well keep it.
 */
void
InvalidateCatalogSnapshotConditionally(void)
{
	if (CatalogSnapshot &&
		ActiveSnapshot == NULL &&
		RegisteredSnapshots == 1)
		InvalidateCatalogSnapshot();
}

/*
 * SnapshotSetCommandId
 *		Propagate CommandCounterIncrement into the static snapshots, if set
 */
void
SnapshotSetCommandId(CommandId curcid)
{
	if (!FirstSnapshotSet)
		return;

	if (CurrentSnapshot)
		CurrentSnapshot->curcid = curcid;
	if (SecondarySnapshot)
		SecondarySnapshot->curcid = curcid;
	/* Should we do the same with CatalogSnapshot? */
}

/*
 * SetTransactionSnapshot
 *		Set the transaction's snapshot from an imported MVCC snapshot.
 *
 * Note that this is very closely tied to GetTransactionSnapshot --- it
 * must take care of all the same considerations as the first-snapshot case
 * in GetTransactionSnapshot.
 */
static void
SetTransactionSnapshot(Snapshot sourcesnap, VirtualTransactionId *sourcevxid,
					   int sourcepid)
{
	/* GPDB: sourcesnap's mode can either be DISTRIBUTED or LOCAL but never
	 * RESTOREPOINT.
	 * This is because there exists no inherent mechanism to definitively
	 * distinguish between snapshot files created in LOCAL and RESTOREPOINT
	 * modes. But for snapshot files created in the DISTRIBUTED mode, there exists
	 * some additional metadata which makes it deterministic to set the sourcesnap's
	 * mode to DISTRIBUTED.
	 * So the caller of this function sets the mode to LOCAL or DISTRIBUTED or
	 * doesn't set the mode at all i.e. LOCAL
	 */
	Assert(sourcesnap->gpSnapshotMode == GP_SNAPSHOT_MODE_LOCAL ||
		   sourcesnap->gpSnapshotMode == GP_SNAPSHOT_MODE_DISTRIBUTED);

	/* Caller should have checked this already */
	Assert(!FirstSnapshotSet);

	/* Better do this to ensure following Assert succeeds. */
	InvalidateCatalogSnapshot();

	Assert(RegisteredSnapshots == 0);
	Assert(FirstXactSnapshot == NULL);
	Assert(!HistoricSnapshotActive());

	/*
	 * Even though we are not going to use the snapshot it computes, we must
	 * call GetSnapshotData, for two reasons: (1) to be sure that
	 * CurrentSnapshotData's XID arrays have been allocated, and (2) to update
	 * RecentXmin and RecentGlobalXmin.  (We could alternatively include those
	 * two variables in exported snapshot files, but it seems better to have
	 * snapshot importers compute reasonably up-to-date values for them.)
	 */

	/*
	 * Pass in DTX_CONTEXT_LOCAL_ONLY to prevent a distributed snapshot from
     * getting created here, as we will be using the one we parsed in
	 * ImportSnapshot.
	 */
	CurrentSnapshot = GetSnapshotData(&CurrentSnapshotData, DTX_CONTEXT_LOCAL_ONLY);
	/*
	 * Now copy appropriate fields from the source snapshot.
	 */
	CurrentSnapshot->xmin = sourcesnap->xmin;
	CurrentSnapshot->xmax = sourcesnap->xmax;
	CurrentSnapshot->xcnt = sourcesnap->xcnt;
	Assert(sourcesnap->xcnt <= GetMaxSnapshotXidCount());
	memcpy(CurrentSnapshot->xip, sourcesnap->xip,
		   sourcesnap->xcnt * sizeof(TransactionId));
	CurrentSnapshot->subxcnt = sourcesnap->subxcnt;
	Assert(sourcesnap->subxcnt <= GetMaxSnapshotSubxidCount());
	memcpy(CurrentSnapshot->subxip, sourcesnap->subxip,
		   sourcesnap->subxcnt * sizeof(TransactionId));
	CurrentSnapshot->suboverflowed = sourcesnap->suboverflowed;
	CurrentSnapshot->takenDuringRecovery = sourcesnap->takenDuringRecovery;

	/*
	 * GPDB: Copy over distributed snapshot if present.
	 */
	if (sourcesnap->gpSnapshotMode == GP_SNAPSHOT_MODE_DISTRIBUTED)
	{
		CurrentSnapshot->gpSnapshotMode = GP_SNAPSHOT_MODE_DISTRIBUTED;
		DistributedSnapshot_Copy(&CurrentSnapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds,
								 &sourcesnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds);
	}
	/* NB: curcid should NOT be copied, it's a local matter */

	/*
	 * Now we have to fix what GetSnapshotData did with MyPgXact->xmin and
	 * TransactionXmin.  There is a race condition: to make sure we are not
	 * causing the global xmin to go backwards, we have to test that the
	 * source transaction is still running, and that has to be done
	 * atomically. So let procarray.c do it.
	 *
	 * Note: in serializable mode, predicate.c will do this a second time. It
	 * doesn't seem worth contorting the logic here to avoid two calls,
	 * especially since it's not clear that predicate.c *must* do this.
	 *
	 * GPDB: don't throw error if we are a hot standby trying to importing
	 * restore point based snapshot.
	 */
	if (IS_RESTOREPOINT_HOT_STANDBY_BACKEND())
	{
		/* nothing to do */
	}
	else if (!ProcArrayInstallImportedXmin(CurrentSnapshot->xmin, sourcevxid))
		ereport(ERROR,
				(errcode(ERRCODE_OBJECT_NOT_IN_PREREQUISITE_STATE),
				 errmsg("could not import the requested snapshot"),
			errdetail("The source process with pid %d is not running anymore.",
						sourcepid)));

	/*
	 * In transaction-snapshot mode, the first snapshot must live until end of
	 * xact, so we must make a copy of it.  Furthermore, if we're running in
	 * serializable mode, predicate.c needs to do its own processing.
	 */
	if (IsolationUsesXactSnapshot())
	{
		if (IsolationIsSerializable())
			SetSerializableTransactionSnapshot(CurrentSnapshot, sourcevxid,
											   sourcepid);
		/* Make a saved copy */
		CurrentSnapshot = CopySnapshot(CurrentSnapshot, false);
		FirstXactSnapshot = CurrentSnapshot;
		/* Mark it as "registered" in FirstXactSnapshot */
		FirstXactSnapshot->regd_count++;
		RegisteredSnapshots++;
	}

	FirstSnapshotSet = true;
}

/*
 * CopySnapshot
 *		Copy the given snapshot.
 *
 * The copy is palloc'd in either TopTransactionContext or TopMemoryContext
 * depending on whether to persist memory across transactions (only needed
 * for cached snapshot used by a hot standby's restore point snapshot mode).
 * The initial refcounts is set to 0. The returned snapshot has the copied flag set.
 */
static Snapshot
CopySnapshot(Snapshot snapshot, bool topLevelContext)
{
	Snapshot	newsnap;
	Size		subxipoff;
	Size		dsoff = 0;
	Size		size;

	Assert(snapshot != InvalidSnapshot);

	if (!IsMVCCSnapshot(snapshot))
		return snapshot;

	/* We allocate any XID arrays needed in the same palloc block. */
	size = subxipoff = sizeof(SnapshotData) +
		snapshot->xcnt * sizeof(TransactionId);
	if (snapshot->subxcnt > 0)
		size += snapshot->subxcnt * sizeof(TransactionId);

	if (snapshot->gpSnapshotMode == GP_SNAPSHOT_MODE_DISTRIBUTED &&
		snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.count > 0)
	{
		dsoff = size;
		size += snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.count *
			sizeof(DistributedTransactionId);
		size += snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.currentLocalXidsCount *
			sizeof(TransactionId);
	}

	if (topLevelContext)
		newsnap = (Snapshot) MemoryContextAlloc(TopMemoryContext, size);
	else
		newsnap = (Snapshot) MemoryContextAlloc(TopTransactionContext, size);

	memcpy(newsnap, snapshot, sizeof(SnapshotData));

	newsnap->regd_count = 0;
	newsnap->active_count = 0;
	newsnap->copied = true;

	/* setup XID array */
	if (snapshot->xcnt > 0)
	{
		newsnap->xip = (TransactionId *) (newsnap + 1);
		memcpy(newsnap->xip, snapshot->xip,
			   snapshot->xcnt * sizeof(TransactionId));
	}
	else
		newsnap->xip = NULL;

	/*
	 * Setup subXID array. Don't bother to copy it if it had overflowed,
	 * though, because it's not used anywhere in that case. Except if it's a
	 * snapshot taken during recovery; all the top-level XIDs are in subxip as
	 * well in that case, so we mustn't lose them.
	 */
	if (snapshot->subxcnt > 0 &&
		(!snapshot->suboverflowed || snapshot->takenDuringRecovery))
	{
		newsnap->subxip = (TransactionId *) ((char *) newsnap + subxipoff);
		memcpy(newsnap->subxip, snapshot->subxip,
			   snapshot->subxcnt * sizeof(TransactionId));
	}
	else
		newsnap->subxip = NULL;

	/* GPDB-specific snapshot info */
	if (snapshot->gpSnapshotMode == GP_SNAPSHOT_MODE_DISTRIBUTED)
	{
		newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.inProgressXidArray = NULL;
		newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.inProgressMappedLocalXids = NULL;
	}
	if (snapshot->gpSnapshotMode == GP_SNAPSHOT_MODE_DISTRIBUTED &&
		snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.count > 0)
	{
		newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.inProgressXidArray =
			(DistributedTransactionId*) ((char *) newsnap + dsoff);
		memcpy(newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.inProgressXidArray,
				snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.inProgressXidArray,
				snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.count *
				sizeof(DistributedTransactionId));

		Assert(snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.count ==
			   newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.count);

		/* Store -1 as the maxCount, to indicate that the array was not malloc'd */
		newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.maxCount = -1;

		/*
		 * Increment offset to point to next chunk of memory allocated for
		 * cache.
		 */
		dsoff +=snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds.count *
			sizeof(DistributedTransactionId);

		/* Copy the local xid cache */
		if (IS_QUERY_DISPATCHER())
		{
			newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.inProgressMappedLocalXids = NULL;
			newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.maxLocalXidsCount = 0;
			newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.currentLocalXidsCount = 0;
		}
		else
		{
			newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.inProgressMappedLocalXids =
				(TransactionId*) ((char *) newsnap + dsoff);
			memcpy(newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.inProgressMappedLocalXids,
				   snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.inProgressMappedLocalXids,
				   snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.currentLocalXidsCount *
				   sizeof(TransactionId));
			newsnap->gpSnapshotInfo.distribSnapshotWithLocalMapping.maxLocalXidsCount =
				snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.currentLocalXidsCount;
		}
	}

	return newsnap;
}

/*
 * FreeSnapshot
 *		Free the memory associated with a snapshot.
 */
static void
FreeSnapshot(Snapshot snapshot)
{
	if (!IsMVCCSnapshot(snapshot))
		return;

	Assert(snapshot->regd_count == 0);
	Assert(snapshot->active_count == 0);
	Assert(snapshot->copied);

	pfree(snapshot);
}

/*
 * PushActiveSnapshot
 *		Set the given snapshot as the current active snapshot
 *
 * If the passed snapshot is a statically-allocated one, or it is possibly
 * subject to a future command counter update, create a new long-lived copy
 * with active refcount=1.  Otherwise, only increment the refcount.
 */
void
PushActiveSnapshot(Snapshot snap)
{
	ActiveSnapshotElt *newactive;

	Assert(snap != InvalidSnapshot);

	newactive = MemoryContextAlloc(TopTransactionContext, sizeof(ActiveSnapshotElt));

	/*
	 * Checking SecondarySnapshot is probably useless here, but it seems
	 * better to be sure.
	 */
	if (snap == CurrentSnapshot || snap == SecondarySnapshot || !snap->copied)
		newactive->as_snap = CopySnapshot(snap, false);
	else
		newactive->as_snap = snap;

	newactive->as_next = ActiveSnapshot;
	newactive->as_level = GetCurrentTransactionNestLevel();

	newactive->as_snap->active_count++;

	ActiveSnapshot = newactive;
}

/*
 * PushCopiedSnapshot
 *		As above, except forcibly copy the presented snapshot.
 *
 * This should be used when the ActiveSnapshot has to be modifiable, for
 * example if the caller intends to call UpdateActiveSnapshotCommandId.
 * The new snapshot will be released when popped from the stack.
 */
void
PushCopiedSnapshot(Snapshot snapshot)
{
	PushActiveSnapshot(CopySnapshot(snapshot, false));
}

/*
 * UpdateActiveSnapshotCommandId
 *
 * Update the current CID of the active snapshot.  This can only be applied
 * to a snapshot that is not referenced elsewhere.
 */
void
UpdateActiveSnapshotCommandId(void)
{
	Assert(ActiveSnapshot != NULL);
	Assert(ActiveSnapshot->as_snap->active_count == 1);
	Assert(ActiveSnapshot->as_snap->regd_count == 0);

	ActiveSnapshot->as_snap->curcid = GetCurrentCommandId(false);
}

/*
 * PopActiveSnapshot
 *
 * Remove the topmost snapshot from the active snapshot stack, decrementing the
 * reference count, and free it if this was the last reference.
 */
void
PopActiveSnapshot(void)
{
	ActiveSnapshotElt *newstack;

	newstack = ActiveSnapshot->as_next;

	Assert(ActiveSnapshot->as_snap->active_count > 0);

	ActiveSnapshot->as_snap->active_count--;

	if (ActiveSnapshot->as_snap->active_count == 0 &&
		ActiveSnapshot->as_snap->regd_count == 0)
		FreeSnapshot(ActiveSnapshot->as_snap);

	pfree(ActiveSnapshot);
	ActiveSnapshot = newstack;

	SnapshotResetXmin();
}

/*
 * GetActiveSnapshot
 *		Return the topmost snapshot in the Active stack.
 */
Snapshot
GetActiveSnapshot(void)
{
	Assert(ActiveSnapshot != NULL);

	return ActiveSnapshot->as_snap;
}

/*
 * ActiveSnapshotSet
 *		Return whether there is at least one snapshot in the Active stack
 */
bool
ActiveSnapshotSet(void)
{
	return ActiveSnapshot != NULL;
}

/*
 * RegisterSnapshot
 *		Register a snapshot as being in use by the current resource owner
 *
 * If InvalidSnapshot is passed, it is not registered.
 */
Snapshot
RegisterSnapshot(Snapshot snapshot)
{
	if (snapshot == InvalidSnapshot)
		return InvalidSnapshot;

	return RegisterSnapshotOnOwner(snapshot, CurrentResourceOwner);
}

/*
 * RegisterSnapshotOnOwner
 *		As above, but use the specified resource owner
 */
Snapshot
RegisterSnapshotOnOwner(Snapshot snapshot, ResourceOwner owner)
{
	Snapshot	snap;

	if (snapshot == InvalidSnapshot)
		return InvalidSnapshot;

	/* Static snapshot?  Create a persistent copy */
	snap = snapshot->copied ? snapshot : CopySnapshot(snapshot, false);

	/* and tell resowner.c about it */
	ResourceOwnerEnlargeSnapshots(owner);
	snap->regd_count++;
	ResourceOwnerRememberSnapshot(owner, snap);

	RegisteredSnapshots++;

	return snap;
}

/*
 * UnregisterSnapshot
 *
 * Decrement the reference count of a snapshot, remove the corresponding
 * reference from CurrentResourceOwner, and free the snapshot if no more
 * references remain.
 */
void
UnregisterSnapshot(Snapshot snapshot)
{
	if (snapshot == NULL)
		return;

	UnregisterSnapshotFromOwner(snapshot, CurrentResourceOwner);
}

/*
 * UnregisterSnapshotFromOwner
 *		As above, but use the specified resource owner
 */
void
UnregisterSnapshotFromOwner(Snapshot snapshot, ResourceOwner owner)
{
	if (snapshot == NULL)
		return;

	Assert(snapshot->regd_count > 0);
	Assert(RegisteredSnapshots > 0);

	ResourceOwnerForgetSnapshot(owner, snapshot);
	RegisteredSnapshots--;
	if (--snapshot->regd_count == 0 && snapshot->active_count == 0)
	{
		FreeSnapshot(snapshot);
		SnapshotResetXmin();
	}
}

/*
 * SnapshotResetXmin
 *
 * If there are no more snapshots, we can reset our PGXACT->xmin to InvalidXid.
 * Note we can do this without locking because we assume that storing an Xid
 * is atomic.
 */
static void
SnapshotResetXmin(void)
{
	if (RegisteredSnapshots == 0 && ActiveSnapshot == NULL)
		MyPgXact->xmin = InvalidTransactionId;
}

/*
 * AtSubCommit_Snapshot
 */
void
AtSubCommit_Snapshot(int level)
{
	ActiveSnapshotElt *active;

	/*
	 * Relabel the active snapshots set in this subtransaction as though they
	 * are owned by the parent subxact.
	 */
	for (active = ActiveSnapshot; active != NULL; active = active->as_next)
	{
		if (active->as_level < level)
			break;
		active->as_level = level - 1;
	}
}

/*
 * AtSubAbort_Snapshot
 *		Clean up snapshots after a subtransaction abort
 */
void
AtSubAbort_Snapshot(int level)
{
	/* Forget the active snapshots set by this subtransaction */
	while (ActiveSnapshot && ActiveSnapshot->as_level >= level)
	{
		ActiveSnapshotElt *next;

		next = ActiveSnapshot->as_next;

		/*
		 * Decrement the snapshot's active count.  If it's still registered or
		 * marked as active by an outer subtransaction, we can't free it yet.
		 */
		Assert(ActiveSnapshot->as_snap->active_count >= 1);
		ActiveSnapshot->as_snap->active_count -= 1;

		if (ActiveSnapshot->as_snap->active_count == 0 &&
			ActiveSnapshot->as_snap->regd_count == 0)
			FreeSnapshot(ActiveSnapshot->as_snap);

		/* and free the stack element */
		pfree(ActiveSnapshot);

		ActiveSnapshot = next;
	}

	SnapshotResetXmin();
}

/*
 * AtEOXact_Snapshot
 *		Snapshot manager's cleanup function for end of transaction
 */
void
AtEOXact_Snapshot(bool isCommit)
{
	/*
	 * In transaction-snapshot mode we must release our privately-managed
	 * reference to the transaction snapshot.  We must decrement
	 * RegisteredSnapshots to keep the check below happy.  But we don't bother
	 * to do FreeSnapshot, for two reasons: the memory will go away with
	 * TopTransactionContext anyway, and if someone has left the snapshot
	 * stacked as active, we don't want the code below to be chasing through a
	 * dangling pointer.
	 */
	if (FirstXactSnapshot != NULL)
	{
		Assert(FirstXactSnapshot->regd_count > 0);
		Assert(RegisteredSnapshots > 0);
		RegisteredSnapshots--;
	}
	FirstXactSnapshot = NULL;

	/*
	 * If we exported any snapshots, clean them up.
	 */
	if (exportedSnapshots != NIL)
	{
		ListCell   *lc;
		/*
		 * Get rid of the files.  Unlink failure is only a WARNING because (1)
		 * it's too late to abort the transaction, and (2) leaving a leaked
		 * file around has little real consequence anyway.
		 */
		foreach(lc, exportedSnapshots)
		{
			ExportedSnapshot *esnap = (ExportedSnapshot *) lfirst(lc);

			if (unlink(esnap->snapfile))
				elog(WARNING, "could not unlink file \"%s\": %m",
					 esnap->snapfile);
		}

		/*
		 * As with the FirstXactSnapshot, we needn't spend any effort on
		 * cleaning up the per-snapshot data structures, but we do need to
		 * adjust the RegisteredSnapshots count to prevent a warning below.
		 *
		 * Note: you might be thinking "why do we have the exportedSnapshots
		 * list at all?  All we need is a counter!".  You're right, but we do
		 * it this way in case we ever feel like improving xmin management.
		 */
		Assert(RegisteredSnapshots >= list_length(exportedSnapshots));
		RegisteredSnapshots -= list_length(exportedSnapshots);

		exportedSnapshots = NIL;
	}

	/* Drop catalog snapshot if any */
	InvalidateCatalogSnapshot();

	/* On commit, complain about leftover snapshots */
	if (isCommit)
	{
		ActiveSnapshotElt *active;

		if (RegisteredSnapshots != 0)
			elog(WARNING, "%d registered snapshots seem to remain after cleanup",
				 RegisteredSnapshots);

		/* complain about unpopped active snapshots */
		for (active = ActiveSnapshot; active != NULL; active = active->as_next)
			elog(WARNING, "snapshot %p still active", active);
	}

	/*
	 * And reset our state.  We don't need to free the memory explicitly --
	 * it'll go away with TopTransactionContext.
	 */
	ActiveSnapshot = NULL;
	RegisteredSnapshots = 0;

	CurrentSnapshot = NULL;
	SecondarySnapshot = NULL;

	FirstSnapshotSet = false;

	SnapshotResetXmin();
}

/*
 * ExportSnapshot
 *		Export the snapshot to a file so that other backends can import it.
 *		Returns the token (the file name) that can be used to import this
 *		snapshot.
 */
char *
ExportSnapshot(Snapshot snapshot)
{
	return ExportSnapshotWithName(snapshot, NULL);
}

/*
 * ExportSnapshotWithName
 * 		GPDB: this is the original upstream ExportSnapshot(), but
 * 		optionally takes a snapshot name to export instead of the default
 *		upstream format. Also, we'll include distributed snapshot too.
 */
char *
ExportSnapshotWithName(Snapshot snapshot, const char *snapshot_name)
{
	TransactionId topXid;
	TransactionId *children;
	ExportedSnapshot *esnap;
	int			nchildren;
	int			addTopXid;
	StringInfoData buf;
	FILE	   *f;
	int			i;
	MemoryContext oldcxt;
	char		path[MAXPGPATH];
	char		pathtmp[MAXPGPATH];

	DistributedSnapshot *distributed_snapshot;
	/*
	 * It's tempting to call RequireTransactionChain here, since it's not very
	 * useful to export a snapshot that will disappear immediately afterwards.
	 * However, we haven't got enough information to do that, since we don't
	 * know if we're at top level or not.  For example, we could be inside a
	 * plpgsql function that is going to fire off other transactions via
	 * dblink.  Rather than disallow perfectly legitimate usages, don't make a
	 * check.
	 *
	 * Also note that we don't make any restriction on the transaction's
	 * isolation level; however, importers must check the level if they are
	 * serializable.
	 */

	/*
	 * Get our transaction ID if there is one, to include in the snapshot.
	 */
	topXid = GetTopTransactionIdIfAny();

	/*
	 * We cannot export a snapshot from a subtransaction because there's no
	 * easy way for importers to verify that the same subtransaction is still
	 * running.
	 */
	if (IsSubTransaction())
		ereport(ERROR,
				(errcode(ERRCODE_ACTIVE_SQL_TRANSACTION),
				 errmsg("cannot export a snapshot from a subtransaction")));

	/*
	 * We do however allow previous committed subtransactions to exist.
	 * Importers of the snapshot must see them as still running, so get their
	 * XIDs to add them to the snapshot.
	 */
	nchildren = xactGetCommittedChildren(&children);

	/*
	 * Generate file path for the snapshot if not given.  We start numbering
	 * of snapshots inside the transaction from 1.
	 */
	if (!snapshot_name)
		snprintf(path, sizeof(path), SNAPSHOT_EXPORT_DIR "/%08X-%08X-%d",
				 MyProc->backendId, MyProc->lxid, list_length(exportedSnapshots) + 1);
	else
		snprintf(path, sizeof(path), SNAPSHOT_EXPORT_DIR "/%s",
				 snapshot_name);

	/*
	 * Copy the snapshot into TopTransactionContext, add it to the
	 * exportedSnapshots list, and mark it pseudo-registered.  We do this to
	 * ensure that the snapshot's xmin is honored for the rest of the
	 * transaction.
	 *
	 * GPDB: do not do this if we are in the restore point based snapshot
	 * mode. Such a snapshot is exported by the startup process and will have
	 * different lifecycle than normal exported snapshots. So don't register it.
	 */
	if (!(InHotStandby && gp_hot_standby_snapshot_mode == HS_SNAPSHOT_RESTOREPOINT))
	{
		snapshot = CopySnapshot(snapshot, false);

		oldcxt = MemoryContextSwitchTo(TopTransactionContext);
		esnap = (ExportedSnapshot *) palloc(sizeof(ExportedSnapshot));
		esnap->snapfile = pstrdup(path);
		esnap->snapshot = snapshot;
		exportedSnapshots = lappend(exportedSnapshots, esnap);
		MemoryContextSwitchTo(oldcxt);

		snapshot->regd_count++;
		RegisteredSnapshots++;
	}

	/*
	 * Fill buf with a text serialization of the snapshot, plus identification
	 * data about this transaction.  The format expected by ImportSnapshot is
	 * pretty rigid: each line must be fieldname:value.
	 */
	initStringInfo(&buf);

	appendStringInfo(&buf, "vxid:%d/%u\n", MyProc->backendId, MyProc->lxid);
	appendStringInfo(&buf, "pid:%d\n", MyProcPid);
	appendStringInfo(&buf, "dbid:%u\n", MyDatabaseId);
	appendStringInfo(&buf, "iso:%d\n", XactIsoLevel);
	appendStringInfo(&buf, "ro:%d\n", XactReadOnly);

	appendStringInfo(&buf, "xmin:%u\n", snapshot->xmin);
	appendStringInfo(&buf, "xmax:%u\n", snapshot->xmax);

	/*
	 * We must include our own top transaction ID in the top-xid data, since
	 * by definition we will still be running when the importing transaction
	 * adopts the snapshot, but GetSnapshotData never includes our own XID in
	 * the snapshot.  (There must, therefore, be enough room to add it.)
	 *
	 * However, it could be that our topXid is after the xmax, in which case
	 * we shouldn't include it because xip[] members are expected to be before
	 * xmax.  (We need not make the same check for subxip[] members, see
	 * snapshot.h.)
	 */
	addTopXid = (TransactionIdIsValid(topXid) &&
		TransactionIdPrecedes(topXid, snapshot->xmax)) ? 1 : 0;
	appendStringInfo(&buf, "xcnt:%d\n", snapshot->xcnt + addTopXid);
	for (i = 0; i < snapshot->xcnt; i++)
		appendStringInfo(&buf, "xip:%u\n", snapshot->xip[i]);
	if (addTopXid)
		appendStringInfo(&buf, "xip:%u\n", topXid);

	/*
	 * Similarly, we add our subcommitted child XIDs to the subxid data. Here,
	 * we have to cope with possible overflow.
	 */
	if (snapshot->suboverflowed ||
		snapshot->subxcnt + nchildren > GetMaxSnapshotSubxidCount())
		appendStringInfoString(&buf, "sof:1\n");
	else
	{
		appendStringInfoString(&buf, "sof:0\n");
		appendStringInfo(&buf, "sxcnt:%d\n", snapshot->subxcnt + nchildren);
		for (i = 0; i < snapshot->subxcnt; i++)
			appendStringInfo(&buf, "sxp:%u\n", snapshot->subxip[i]);
		for (i = 0; i < nchildren; i++)
			appendStringInfo(&buf, "sxp:%u\n", children[i]);
	}
	appendStringInfo(&buf, "rec:%u\n", snapshot->takenDuringRecovery);

	/*
	 * GPDB: Serialize distributed snapshot if present.
	 */
	if (snapshot->gpSnapshotMode == GP_SNAPSHOT_MODE_DISTRIBUTED)
	{
		distributed_snapshot = &snapshot->gpSnapshotInfo.distribSnapshotWithLocalMapping.ds;
		appendStringInfo(&buf, "dstimestamp:%u\n", distributed_snapshot->distribTransactionTimeStamp);
		appendStringInfo(&buf, "dsxminall:%u\n", distributed_snapshot->xminAllDistributedSnapshots);
		appendStringInfo(&buf, "dsid:%d\n", distributed_snapshot->distribSnapshotId);
		appendStringInfo(&buf, "dsxmin:%u\n", distributed_snapshot->xmin);
		appendStringInfo(&buf, "dsxmax:%u\n", distributed_snapshot->xmax);
		appendStringInfo(&buf, "dsxcnt:%d\n", distributed_snapshot->count);
		for (i = 0; i < distributed_snapshot->count; i++)
			appendStringInfo(&buf, "dsxip:%u\n", distributed_snapshot->inProgressXidArray[i]);
	}

	/*
	 * Now write the text representation into a file.  We first write to a
	 * ".tmp" filename, and rename to final filename if no error.  This
	 * ensures that no other backend can read an incomplete file
	 * (ImportSnapshot won't allow it because of its valid-characters check).
	 */
	snprintf(pathtmp, sizeof(pathtmp), "%s.tmp", path);
	if (!(f = AllocateFile(pathtmp, PG_BINARY_W)))
		ereport(ERROR,
				(errcode_for_file_access(),
				 errmsg("could not create file \"%s\": %m", pathtmp)));

	if (fwrite(buf.data, buf.len, 1, f) != 1)
		ereport(ERROR,
				(errcode_for_file_access(),
				 errmsg("could not write to file \"%s\": %m", pathtmp)));

	/* no fsync() since file need not survive a system crash */

	if (FreeFile(f))
		ereport(ERROR,
				(errcode_for_file_access(),
				 errmsg("could not write to file \"%s\": %m", pathtmp)));

	/*
	 * Now that we have written everything into a .tmp file, rename the file
	 * to remove the .tmp suffix.
	 */
	if (rename(pathtmp, path) < 0)
		ereport(ERROR,
				(errcode_for_file_access(),
				 errmsg("could not rename file \"%s\" to \"%s\": %m",
						pathtmp, path)));

	SIMPLE_FAULT_INJECTOR("export_snapshot_completed");
	/*
	 * The basename of the file is what we return from pg_export_snapshot().
	 * It's already in path in a textual format and we know that the path
	 * starts with SNAPSHOT_EXPORT_DIR.  Skip over the prefix and the slash
	 * and pstrdup it so as not to return the address of a local variable.
	 */
	return pstrdup(path + strlen(SNAPSHOT_EXPORT_DIR) + 1);
}

/*
 * pg_export_snapshot
 *		SQL-callable wrapper for ExportSnapshot.
 */
Datum
pg_export_snapshot(PG_FUNCTION_ARGS)
{
	char	   *snapshotName;

	snapshotName = ExportSnapshot(GetActiveSnapshot());
	PG_RETURN_TEXT_P(cstring_to_text(snapshotName));
}


/*
 * Parsing subroutines for ImportSnapshot: parse a line with the given
 * prefix followed by a value, and advance *s to the next line.  The
 * filename is provided for use in error messages.
 */
static int
parseIntFromText(const char *prefix, char **s, const char *filename)
{
	char	   *ptr = *s;
	int			prefixlen = strlen(prefix);
	int			val;

	if (strncmp(ptr, prefix, prefixlen) != 0)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	ptr += prefixlen;
	if (sscanf(ptr, "%d", &val) != 1)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	ptr = strchr(ptr, '\n');
	if (!ptr)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	*s = ptr + 1;
	return val;
}

static TransactionId
parseXidFromText(const char *prefix, char **s, const char *filename)
{
	char	   *ptr = *s;
	int			prefixlen = strlen(prefix);
	TransactionId val;

	if (strncmp(ptr, prefix, prefixlen) != 0)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	ptr += prefixlen;
	if (sscanf(ptr, "%u", &val) != 1)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	ptr = strchr(ptr, '\n');
	if (!ptr)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	*s = ptr + 1;
	return val;
}

static void
parseVxidFromText(const char *prefix, char **s, const char *filename,
				  VirtualTransactionId *vxid)
{
	char	   *ptr = *s;
	int			prefixlen = strlen(prefix);

	if (strncmp(ptr, prefix, prefixlen) != 0)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	ptr += prefixlen;
	if (sscanf(ptr, "%d/%u", &vxid->backendId, &vxid->localTransactionId) != 2)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	ptr = strchr(ptr, '\n');
	if (!ptr)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", filename)));
	*s = ptr + 1;
}

/*
 * ImportSnapshot
 *		Import a previously exported snapshot.  The argument should be a
 *		filename in SNAPSHOT_EXPORT_DIR.  Load the snapshot from that file.
 *		This is called by "SET TRANSACTION SNAPSHOT 'foo'".
 * 		GPDB: this can be called when using restore point based snapshot mode.
 * 		Certain upstream checks need to be skipped under that mode.
 */
void
ImportSnapshot(const char *idstr)
{
	char		path[MAXPGPATH];
	FILE	   *f;
	struct stat stat_buf;
	char	   *filebuf;
	int			xcnt;
	int			dxcnt;
	int			i;
	VirtualTransactionId src_vxid;
	int			src_pid;
	Oid			src_dbid;
	int			src_isolevel;
	bool		src_readonly;
	SnapshotData snapshot;
	DistributedSnapshot *distributed_snapshot;

	/*
	 * Must be at top level of a fresh transaction.  Note in particular that
	 * we check we haven't acquired an XID --- if we have, it's conceivable
	 * that the snapshot would show it as not running, making for very screwy
	 * behavior.
	 */
	if (FirstSnapshotSet ||
		GetTopTransactionIdIfAny() != InvalidTransactionId ||
		IsSubTransaction())
		ereport(ERROR,
				(errcode(ERRCODE_ACTIVE_SQL_TRANSACTION),
		errmsg("SET TRANSACTION SNAPSHOT must be called before any query")));

	/*
	 * If we are in read committed mode then the next query would execute with
	 * a new snapshot thus making this function call quite useless.
	 */
	if (!IsolationUsesXactSnapshot())
		ereport(ERROR,
				(errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
				errmsg("a snapshot-importing transaction must have isolation level SERIALIZABLE or REPEATABLE READ")));

	/*
	 * Verify the identifier: only 0-9, A-F and hyphens are allowed.  We do
	 * this mainly to prevent reading arbitrary files.
	 *
	 * GPDB: restore point based snapshot mode has special
	 * snapshot name which allows any characters.
	 */
	if (strspn(idstr, "0123456789ABCDEF-") != strlen(idstr) && !IS_RESTOREPOINT_HOT_STANDBY_BACKEND())
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
				 errmsg("invalid snapshot identifier: \"%s\"", idstr)));

	/* OK, read the file */
	snprintf(path, MAXPGPATH, SNAPSHOT_EXPORT_DIR "/%s", idstr);

	f = AllocateFile(path, PG_BINARY_R);
	if (!f)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
				 errmsg("invalid snapshot identifier: \"%s\"", idstr)));

	/* get the size of the file so that we know how much memory we need */
	if (fstat(fileno(f), &stat_buf))
		elog(ERROR, "could not stat file \"%s\": %m", path);

	/* and read the file into a palloc'd string */
	filebuf = (char *) palloc(stat_buf.st_size + 1);
	if (fread(filebuf, stat_buf.st_size, 1, f) != 1)
		elog(ERROR, "could not read file \"%s\": %m", path);

	filebuf[stat_buf.st_size] = '\0';

	FreeFile(f);

	/*
	 * Construct a snapshot struct by parsing the file content.
	 */
	memset(&snapshot, 0, sizeof(snapshot));

	parseVxidFromText("vxid:", &filebuf, path, &src_vxid);
	src_pid = parseIntFromText("pid:", &filebuf, path);
	/* we abuse parseXidFromText a bit here ... */
	src_dbid = parseXidFromText("dbid:", &filebuf, path);
	src_isolevel = parseIntFromText("iso:", &filebuf, path);
	src_readonly = parseIntFromText("ro:", &filebuf, path);

	snapshot.xmin = parseXidFromText("xmin:", &filebuf, path);
	snapshot.xmax = parseXidFromText("xmax:", &filebuf, path);

	snapshot.xcnt = xcnt = parseIntFromText("xcnt:", &filebuf, path);

	/* sanity-check the xid count before palloc */
	if (xcnt < 0 || xcnt > GetMaxSnapshotXidCount())
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", path)));

	snapshot.xip = (TransactionId *) palloc(xcnt * sizeof(TransactionId));
	for (i = 0; i < xcnt; i++)
		snapshot.xip[i] = parseXidFromText("xip:", &filebuf, path);

	snapshot.suboverflowed = parseIntFromText("sof:", &filebuf, path);

	if (!snapshot.suboverflowed)
	{
		snapshot.subxcnt = xcnt = parseIntFromText("sxcnt:", &filebuf, path);

		/* sanity-check the xid count before palloc */
		if (xcnt < 0 || xcnt > GetMaxSnapshotSubxidCount())
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
					 errmsg("invalid snapshot data in file \"%s\"", path)));

		snapshot.subxip = (TransactionId *) palloc(xcnt * sizeof(TransactionId));
		for (i = 0; i < xcnt; i++)
			snapshot.subxip[i] = parseXidFromText("sxp:", &filebuf, path);
	}
	else
	{
		snapshot.subxcnt = 0;
		snapshot.subxip = NULL;
	}

	snapshot.takenDuringRecovery = parseIntFromText("rec:", &filebuf, path);

	/*
	 * GPDB: Extract distributed snapshot
	 * Importing a distributed snapshot in utility mode is not allowed because
	 * functionality to dispatch pg_export_snapshot to all segments and create
	 * a snapshot with ds fields in each segments datadir is not implemented.
	 * Since there is no reliable way to export a utility mode distributed snapshot,
	 * we have no way to judge its provenance.
	 */
	if(*filebuf != '\0')
	{
		if (Gp_role == GP_ROLE_UTILITY) {
			ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				errmsg("cannot import distributed snapshot in utility mode"),
				errhint("export the snapshot in utility mode")));
		}
		distributed_snapshot = &snapshot.gpSnapshotInfo.distribSnapshotWithLocalMapping.ds;
		distributed_snapshot->distribTransactionTimeStamp = parseXidFromText("dstimestamp:", &filebuf, path);
		distributed_snapshot->xminAllDistributedSnapshots = parseXidFromText("dsxminall:", &filebuf, path);
		distributed_snapshot->distribSnapshotId = parseIntFromText("dsid:", &filebuf, path);
		distributed_snapshot->xmin = parseXidFromText("dsxmin:", &filebuf, path);
		distributed_snapshot->xmax = parseXidFromText("dsxmax:", &filebuf, path);
		distributed_snapshot->count = dxcnt = parseIntFromText("dsxcnt:", &filebuf, path);

		/* sanity-check dsxmin and the xid count before palloc */
		if (distributed_snapshot->xmin < distributed_snapshot->xminAllDistributedSnapshots ||
			(dxcnt < 0 || dxcnt > GetMaxSnapshotDistributedXidCount())
			)
			ereport(ERROR,
					(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
					errmsg("invalid snapshot data in file \"%s\"", path)));

		distributed_snapshot->inProgressXidArray = (DistributedTransactionId *) palloc(dxcnt * sizeof(DistributedTransactionId));
		for (i = 0; i < dxcnt; i++)
			distributed_snapshot->inProgressXidArray[i] = parseXidFromText("dsxip:", &filebuf, path);
		snapshot.gpSnapshotMode = GP_SNAPSHOT_MODE_DISTRIBUTED;
	}

	/*
	 * Do some additional sanity checking, just to protect ourselves.  We
	 * don't trouble to check the array elements, just the most critical
	 * fields.
	 *
	 * GPDB: restore point snapshot is generated by startup process which
	 * doesn't have valid vxid or dbid. Skip the checks.
	 */
	if ((!IS_RESTOREPOINT_HOT_STANDBY_BACKEND() && (!VirtualTransactionIdIsValid(src_vxid) ||
		!OidIsValid(src_dbid))) ||
		!TransactionIdIsNormal(snapshot.xmin) ||
		!TransactionIdIsNormal(snapshot.xmax))
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_TEXT_REPRESENTATION),
				 errmsg("invalid snapshot data in file \"%s\"", path)));

	/*
	 * If we're serializable, the source transaction must be too, otherwise
	 * predicate.c has problems (SxactGlobalXmin could go backwards).  Also, a
	 * non-read-only transaction can't adopt a snapshot from a read-only
	 * transaction, as predicate.c handles the cases very differently.
	 */
	if (IsolationIsSerializable())
	{
		if (src_isolevel != XACT_SERIALIZABLE)
			ereport(ERROR,
					(errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
					 errmsg("a serializable transaction cannot import a snapshot from a non-serializable transaction")));
		if (src_readonly && !XactReadOnly)
			ereport(ERROR,
					(errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
					 errmsg("a non-read-only serializable transaction cannot import a snapshot from a read-only transaction")));
	}

	/*
	 * We cannot import a snapshot that was taken in a different database,
	 * because vacuum calculates OldestXmin on a per-database basis; so the
	 * source transaction's xmin doesn't protect us from data loss.  This
	 * restriction could be removed if the source transaction were to mark its
	 * xmin as being globally applicable.  But that would require some
	 * additional syntax, since that has to be known when the snapshot is
	 * initially taken.  (See pgsql-hackers discussion of 2011-10-21.)
	 *
	 * GPDB: restore point snapshot is generated by startup process which
	 * does not have valid dbid.
	 */
	AssertImply(IS_RESTOREPOINT_HOT_STANDBY_BACKEND(), src_dbid != MyDatabaseId);
	if (src_dbid != MyDatabaseId && !IS_RESTOREPOINT_HOT_STANDBY_BACKEND())
		ereport(ERROR,
				(errcode(ERRCODE_FEATURE_NOT_SUPPORTED),
			  errmsg("cannot import a snapshot from a different database")));

	/* OK, install the snapshot */
	SetTransactionSnapshot(&snapshot, &src_vxid, src_pid);
}

/*
 * ReadXminFromSnapshot
 *		GPDB: A partial ImportSnapshot - just read up to xmin and return the value.
 *		Since we don't do SetTransactionSnapshot here, we don't check the various
 * 		conditions as in ImportSnapshot.
 */
static TransactionId ReadXminFromSnapshot(const char *idstr)
{
	char		path[MAXPGPATH];
	FILE	   *f;
	struct stat stat_buf;
	char	   *filebuf;
	VirtualTransactionId src_vxid;
	TransactionId 		xmin;

	snprintf(path, MAXPGPATH, SNAPSHOT_EXPORT_DIR "/%s", idstr);

	f = AllocateFile(path, PG_BINARY_R);
	if (!f)
		ereport(ERROR,
				(errcode(ERRCODE_INVALID_PARAMETER_VALUE),
				 errmsg("invalid snapshot identifier: \"%s\"", idstr)));

	/* get the size of the file so that we know how much memory we need */
	if (fstat(fileno(f), &stat_buf))
		elog(ERROR, "could not stat file \"%s\": %m", path);

	/* and read the file into a palloc'd string */
	filebuf = (char *) palloc(stat_buf.st_size + 1);
	if (fread(filebuf, stat_buf.st_size, 1, f) != 1)
		elog(ERROR, "could not read file \"%s\": %m", path);

	filebuf[stat_buf.st_size] = '\0';

	FreeFile(f);

	parseVxidFromText("vxid:", &filebuf, path, &src_vxid);
	(void) parseIntFromText("pid:", &filebuf, path);
	/* we abuse parseXidFromText a bit here ... */
	(void) parseXidFromText("dbid:", &filebuf, path);
	(void) parseIntFromText("iso:", &filebuf, path);
	(void) parseIntFromText("ro:", &filebuf, path);

	xmin = parseXidFromText("xmin:", &filebuf, path);

	return xmin;
}

/*
 * XactHasExportedSnapshots
 *		Test whether current transaction has exported any snapshots.
 */
bool
XactHasExportedSnapshots(void)
{
	return (exportedSnapshots != NIL);
}

/*
 * DeleteAllExportedSnapshotFiles
 *		Clean up any files that have been left behind by a crashed backend
 *		that had exported snapshots before it died.
 *
 * 		If save_rp_snapshot is true and if we are in 'restorepoint' snapshot
 * 		mode, we don't delete the snapshot that's still in use as indicated
 * 		by gp_hot_standby_snapshot_restore_point_name.
 * 		Otherwise, we delete all snapshots (e.g. we are not in 'restorepoint'
 * 		snapshot mode or we are just being promoted, in either case the
 * 		gp_hot_standby_snapshot_restore_point_name snapshot would be used).
 *
 * This should be called during database startup or crash recovery.
 */
void
DeleteAllExportedSnapshotFiles(bool save_rp_snapshot)
{
	char		buf[MAXPGPATH + sizeof(SNAPSHOT_EXPORT_DIR)];
	DIR		   *s_dir;
	struct dirent *s_de;
	char rp_snapshot_in_use[MAXRPSNAPSHOTNAMELEN];

	if (save_rp_snapshot && gp_hot_standby_snapshot_restore_point_name)
		RpSnapshotFileName(rp_snapshot_in_use, gp_hot_standby_snapshot_restore_point_name);

	if (!(s_dir = AllocateDir(SNAPSHOT_EXPORT_DIR)))
	{
		/*
		 * We really should have that directory in a sane cluster setup. But
		 * then again if we don't, it's not fatal enough to make it FATAL.
		 * Since we're running in the postmaster, LOG is our best bet.
		 */
		elog(LOG, "could not open directory \"%s\": %m", SNAPSHOT_EXPORT_DIR);
		return;
	}

	while ((s_de = ReadDir(s_dir, SNAPSHOT_EXPORT_DIR)) != NULL)
	{
		if (strcmp(s_de->d_name, ".") == 0 ||
			strcmp(s_de->d_name, "..") == 0)
			continue;

		/*
		 * GPDB: if we are under 'restorepoint' mode, don't delete the snapshot
		 * specified by the gp_hot_standby_snapshot_restore_point_name.
		 * That will still be needed after restart - we'll register it in
		 * ScanAndRememberRpSnapshot() later.
		 */
		if (save_rp_snapshot && gp_hot_standby_snapshot_mode == HS_SNAPSHOT_RESTOREPOINT 
					&& gp_hot_standby_snapshot_restore_point_name)
		{
			ereport((Debug_print_full_dtm ? LOG : DEBUG5),
					(errmsg("skip removing restore point based snapshot \"%s\" because it is still in use",
						s_de->d_name)));

			if (strcmp(s_de->d_name, rp_snapshot_in_use) == 0)
				continue;
		}

		snprintf(buf, sizeof(buf), SNAPSHOT_EXPORT_DIR "/%s", s_de->d_name);
		/* Again, unlink failure is not worthy of FATAL */
		if (unlink(buf))
			elog(LOG, "could not unlink file \"%s\": %m", buf);
	}

	FreeDir(s_dir);
}

/*
 * CreateAndExportRestorePointSnapshot
 * 		GPDB: create and export snapshot for a given restore point name.
 *
 * Also remember this restore point name in the shared hash table - a normal
 * backend will use that to import the corresponding snapshot.
 *
 * NB: since this is called on startup process, it is important that we keep
 * memory tidy. All new memory should be allocated in RpSnapshotMemoryContext
 * and freed at the end of the function.
 */
void
CreateAndExportRestorePointSnapshot(const char *rpname)
{
	RestorePointInfo 		rp;
	bool 				found;
	char 				hashkey[MAXFNAMELEN];
	char 				snapshotname[MAXRPSNAPSHOTNAMELEN];
	Snapshot 			snapshot;
	MemoryContext 			oldcxt;
	DtxContext 			oldDtxCxt;

	Assert(RpSnapshotMemoryContext);
	oldcxt = MemoryContextSwitchTo(RpSnapshotMemoryContext);

	MemSet(hashkey, 0, MAXFNAMELEN);
	strncpy(hashkey, rpname, MAXFNAMELEN);
	RpSnapshotFileName(snapshotname, hashkey);

	LWLockAcquire(RestorePointSnapshotHashLock, LW_EXCLUSIVE);

	/* skip if we cannot create more snapshots */
	if (hash_get_num_entries(RestorePointSnapshotHash) >= gp_max_restore_point_snapshots)
	{
		ereport(WARNING,
				(errmsg("cannot create snapshot for \"%s\", gp_max_restore_point_snapshots reached", hashkey),
				errhint("Consider increasing gp_max_restore_point_snapshots.")));

		goto cleanup;
	}

	rp = hash_search(RestorePointSnapshotHash, hashkey, HASH_ENTER, &found);

	/*
	 * We currently ignore it if the RP is already active. The alternative
	 * is to update the snapshot for that RP, but we cannot guarantee all
	 * coordinator and segments have done that when a query comes.
	 */
	if (found)
	{
		ereport(WARNING,
				(errmsg("skipping snapshot export for duplicate restore point \"%s\"", hashkey),
				errhint("Create restore points with unique names.")));

		goto cleanup;
	}

	/* Temporarily set the dtx context for creating snapshot. */
	oldDtxCxt = DistributedTransactionContext;
	DistributedTransactionContext = DTX_CONTEXT_CREATE_RP_SNAPSHOT;

	snapshot = GetTransactionSnapshot();
	strncpy(snapshot->gpSnapshotInfo.rpname, hashkey, MAXFNAMELEN);
	ExportSnapshotWithName(snapshot, snapshotname);

	DistributedTransactionContext = oldDtxCxt;

	rp->xmin = snapshot->xmin;

	ereport((Debug_print_full_dtm ? LOG : DEBUG5),
			(errmsg("created and exported snapshot \"%s\"for restore point \"%s\"",
				snapshotname, hashkey)));

cleanup:
	LWLockRelease(RestorePointSnapshotHashLock);

	MemoryContextSwitchTo(oldcxt);
	MemoryContextReset(RpSnapshotMemoryContext);
}

/*
 * DeleteExportedSnapshotFile
 *		Similar to DeleteAllExportedSnapshotFiles(), just delete one single file.
 *
 * GPDB: this is called after invalidating restore point in case of snapshot
 * conflict for hot standby.
 */
void
DeleteExportedSnapshotFile(const char* filename)
{
	char		buf[MAXPGPATH + sizeof(SNAPSHOT_EXPORT_DIR)];

	snprintf(buf, sizeof(buf), SNAPSHOT_EXPORT_DIR "/%s", filename);

	/*
	 * Use durable unlink in case system crashed but we don't want to
	 * ScanAndRememberRpSnapshot this snapshot anymore.
	 */
	durable_unlink(buf, WARNING);
}

/*
 * ScanAndRememberRpSnapshot
 *		Scan the pg_snapshots directory and remember the snapshot for
 * 		the restore point as indicated by gp_hot_standby_snapshot_restore_point_name.
 */
void
ScanAndRememberRpSnapshot(void)
{
	DIR			*s_dir;
	struct dirent		*s_de;
	RestorePointInfo 	rp;
	char 			rpname[MAXFNAMELEN];
	char 			rp_snapshot_in_use[MAXRPSNAPSHOTNAMELEN];
	MemoryContext 		oldcxt;
	bool 			found = false;

	/* no need if no restore point is in use */
	if (!gp_hot_standby_snapshot_restore_point_name)
		return;

	Assert(RpSnapshotMemoryContext);

	oldcxt = MemoryContextSwitchTo(RpSnapshotMemoryContext);

	RpSnapshotFileName(rp_snapshot_in_use, gp_hot_standby_snapshot_restore_point_name);

	s_dir = AllocateDir(SNAPSHOT_EXPORT_DIR);

	while ((s_de = ReadDirExtended(s_dir, SNAPSHOT_EXPORT_DIR, LOG)) != NULL)
	{
		if (strcmp(s_de->d_name, rp_snapshot_in_use) != 0)
			continue;

		found = true;
		MemSet(rpname, 0, MAXFNAMELEN);
		StrNCpy(rpname, gp_hot_standby_snapshot_restore_point_name, MAXFNAMELEN);

		/* no need to acquire RestorePointSnapshotHashLock as we don't allow connection yet */
		rp = hash_search(RestorePointSnapshotHash, rpname, HASH_ENTER, NULL);
		rp->xmin = ReadXminFromSnapshot(s_de->d_name);

		ereport((Debug_print_full_dtm ? LOG : DEBUG5),
				(errmsg("found restore point based snapshot \"%s\" and register it",
					s_de->d_name)));
	}

	if (!found)
		ereport(WARNING,
				(errmsg("did not find snapshot file \"%s\" for restore point \"%s\"",
					rp_snapshot_in_use, gp_hot_standby_snapshot_restore_point_name),
				errdetail("The snapshot might have been invalidated before restart."),
				errhint("Create a new restore point and seet gp_hot_standby_snapshot_restore_point_name.")));

	FreeDir(s_dir);

	MemoryContextSwitchTo(oldcxt);
	MemoryContextReset(RpSnapshotMemoryContext);
}

/*
 * ThereAreNoPriorRegisteredSnapshots
 *		Is the registered snapshot count less than or equal to one?
 *
 * Don't use this to settle important decisions.  While zero registrations and
 * no ActiveSnapshot would confirm a certain idleness, the system makes no
 * guarantees about the significance of one registered snapshot.
 */
bool
ThereAreNoPriorRegisteredSnapshots(void)
{
	if (RegisteredSnapshots <= 1)
		return true;

	return false;
}

/*
 * Setup a snapshot that replaces normal catalog snapshots that allows catalog
 * access to behave just like it did at a certain point in the past.
 *
 * Needed for logical decoding.
 */
void
SetupHistoricSnapshot(Snapshot historic_snapshot, HTAB *tuplecids)
{
	Assert(historic_snapshot != NULL);

	/* setup the timetravel snapshot */
	HistoricSnapshot = historic_snapshot;

	/* setup (cmin, cmax) lookup hash */
	tuplecid_data = tuplecids;
}


/*
 * Make catalog snapshots behave normally again.
 */
void
TeardownHistoricSnapshot(bool is_error)
{
	HistoricSnapshot = NULL;
	tuplecid_data = NULL;
}

bool
HistoricSnapshotActive(void)
{
	return HistoricSnapshot != NULL;
}

HTAB *
HistoricSnapshotGetTupleCids(void)
{
	Assert(HistoricSnapshotActive());
	return tuplecid_data;
}
