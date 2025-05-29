--
-- Test that we tear down properly during query cancellation in the presence
-- of ExecutorEnd_hooks such as auto_explain. We should NOT be invoking them
-- during transaction or subtransaction abort. Please refer to commit
-- 7981c34279fbddc254cfccb9a2eec4b35e692a12 for details on why.
--
-- Unfortunately, in GPDB we have to run a variety of MPP specific cleanup and
-- we had to invoke ExecutorEnd() in this context. This led us to blow up:
--
-- FailedAssertion("!(IsTransactionState())", File: "catcache.c", Line: 1265)
-- ExceptionalCondition assert.c:46
-- SearchCatCache catcache.c:1093
-- SearchSysCache syscache.c:1021
-- get_rel_name lsyscache.c:2316
-- set_rtable_names ruleutils.c:2947
-- select_rtable_names_for_explain ruleutils.c:2856
-- ExplainPrintPlan explain.c:755
-- explain_ExecutorEnd auto_explain.c:346
-- ExecutorEnd execMain.c:1315
-- PortalCleanup portalcmds.c:377
-- AtSubAbort_Portals portalmem.c:1034
-- AbortSubTransaction xact.c:5653
-- ...
-- The above was when we were in a subtransaction block and we were aborting, in
-- the presence of auto_explain.
--
-- We have now remedied the problem by extracting the MPP specific teardown
-- from ExecutorEnd().
--

-- Case 1: Test cleanup in regular abort case. Earlier, we would trip the
-- aforementioned Assert while trying to look-up the relname for pg_database
-- from ExplainPrintPlan() while we were aborting.

CREATE OR REPLACE FUNCTION portal_abort()
    RETURNS VOID
    LANGUAGE plpgsql
    VOLATILE
AS $$
DECLARE
    r RECORD; /* in func */
BEGIN /* in func */
    FOR r IN /* in func */
        SELECT * FROM pg_database /* in func */
        LOOP /* in func */
    PERFORM pg_sleep(100); /* in func */
        END LOOP; /* in func */
END; /* in func */
$$;

0: load 'auto_explain';
0: set auto_explain.log_nested_statements to on;
0: set auto_explain.log_min_duration= 0;
0&: select portal_abort();

select pg_cancel_backend(pid) from pg_stat_activity WHERE query = 'select portal_abort();';

0<:
0q:

-- Case 2: Test cleanup in subtx abort case. Earlier, we would trip the
-- aforementioned Assert while trying to look-up the relname for pg_database
-- from ExplainPrintPlan() while we were sub-aborting. The EXCEPTION clause
-- establishes the necessary subtransaction context.

CREATE OR REPLACE FUNCTION portal_subabort()
    RETURNS VOID
    LANGUAGE plpgsql
    VOLATILE
AS $$
DECLARE
    r RECORD; /* in func */
BEGIN /* in func */
FOR r IN /* in func */
    SELECT * FROM pg_database /* in func */
    LOOP /* in func */
PERFORM pg_sleep(100); /* in func */
    END LOOP; /* in func */
EXCEPTION /* in func */
    WHEN OTHERS THEN /* in func */
        RAISE NOTICE 'Encountered exception'; /* in func */
END; /* in func */
$$;

0: load 'auto_explain';
0: set auto_explain.log_nested_statements to on;
0: set auto_explain.log_min_duration= 0;
0&: select portal_subabort();

select pg_cancel_backend(pid) from pg_stat_activity WHERE query = 'select portal_subabort();';

0<:
0q:

-- Case 3: Test cleanup in abort case, where an MPP context is present. This is
-- different from Case 1 in the sense that Case 1 didn't have an MPP context per
-- se (as it was a catalog query and mppExecutorFinishup() was mostly a no-op).
-- This is just to ensure that we clean up the MPP context correctly in addition
-- to avoiding calling the general ExecutorEnd() infrastructure.

CREATE TABLE portalmpp_t1(a int, b int, c int);
CREATE TABLE portalmpp_t2(a int, b int, c int);
INSERT INTO portalmpp_t1 SELECT i,i,i FROM generate_series(1, 10) i;
INSERT INTO portalmpp_t2 SELECT i,i,i FROM generate_series(1, 10) i;
CREATE OR REPLACE FUNCTION portalmpp_abort()
    RETURNS VOID
    LANGUAGE plpgsql
    VOLATILE
AS $$
DECLARE
    r RECORD; /* in func */
BEGIN /* in func */
    FOR r IN /* in func */
        SELECT * FROM portalmpp_t1 join portalmpp_t2 on portalmpp_t1.b = portalmpp_t2.b /* in func */
        LOOP /* in func */
    PERFORM pg_sleep(100); /* in func */
        END LOOP; /* in func */
END; /* in func */
$$;

0: load 'auto_explain';
0: set auto_explain.log_nested_statements to on;
0: set auto_explain.log_min_duration= 0;
0&: select portalmpp_abort();

select pg_cancel_backend(pid) from pg_stat_activity WHERE query = 'select portalmpp_abort();';

0<:
0q:

-- Case4: Test cleaning up the interconnect_context members after calling
-- TeardownInterconnect() after we finish and cleanup MPP resource in PortalCleanup
create table portalmpp_ic(a int);
insert into portalmpp_ic select i from generate_series(1, 10) i;

select a / 0 from portalmpp_ic;
