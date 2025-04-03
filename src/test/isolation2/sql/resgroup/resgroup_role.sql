-- Behavioral tests to showcase that we always use the current_user to determine
-- which resource group that the statement should belong to. Also, even though
-- we may use the current_user to route the statement, we may still use the
-- session_user in resource group views.

0: CREATE RESOURCE GROUP rg_role_test1 WITH (cpu_max_percent=10);
0: CREATE RESOURCE GROUP rg_role_test2 WITH (cpu_max_percent=10);
0: CREATE ROLE rg_role_test_role1 RESOURCE GROUP rg_role_test1;
0: CREATE ROLE rg_role_test_role2 RESOURCE GROUP rg_role_test2;

--
-- SET ROLE
--

-- Explicit transaction
1: SET ROLE rg_role_test_role1;
1: BEGIN;
-- Implicit transaction
2: SET ROLE rg_role_test_role2;
2&: SELECT pg_sleep(10);
-- We should see 1 in rg_role_test1 and 1 in rg_role_test2
0: SELECT groupname, num_running FROM gp_toolkit.gp_resgroup_status WHERE groupname IN ('rg_role_test1', 'rg_role_test2');
-- We should see 1 running in rg_role_test1 and 1 in rg_role_test2, but usename will report the session user
-- and not the current user for the query
0: SELECT usename, rsgname, query FROM pg_stat_activity WHERE rsgname IN ('rg_role_test1', 'rg_role_test2');
0: SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE query = ' SELECT pg_sleep(10);';
1: END;
1q:
2<:
2q:

--
-- SET SESSION AUTHORIZATION
--
-- Explicit transaction
1: SET SESSION AUTHORIZATION rg_role_test_role1;
1: BEGIN;
-- Implicit transaction
2: SET SESSION AUTHORIZATION rg_role_test_role2;
2&: SELECT pg_sleep(10);
-- We should see 1 in rg_role_test1 and 1 in rg_role_test2
0: SELECT groupname, num_running FROM gp_toolkit.gp_resgroup_status WHERE groupname IN ('rg_role_test1', 'rg_role_test2');
-- We should see 1 running in rg_role_test1 and 1 in rg_role_test2, but usename will report the session user
-- and not the current user for the query
0: SELECT usename, rsgname, query FROM pg_stat_activity WHERE rsgname IN ('rg_role_test1', 'rg_role_test2');
0: SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE query = 'SELECT pg_sleep(10);';
1: END;
1q:
2<:
2q:

--
-- Executing a SECURITY DEFINER function
--

-- It may seem that because rg_run_as_secd() is to be executed as
-- rg_role_test_role2, the owner of rg_run_as_secd(), that it will be allocated
-- to rg_role_test1. However, since the portal is created prior to the
-- current_user switch for SECURITY DEFINER in the function manager, we end up
-- allocating the statement to rg_role_test1, according to the "current" current_user.
1: SET ROLE rg_role_test_role2;
1: CREATE FUNCTION rg_run_as_secd() RETURNS VOID AS 'SELECT pg_sleep(10000000);'
    LANGUAGE SQL SECURITY DEFINER;
1: SET ROLE rg_role_test_role1;
1&: SELECT rg_run_as_secd();
-- We should see 1 in rg_role_test1
0: SELECT groupname, num_running FROM gp_toolkit.gp_resgroup_status WHERE groupname IN ('rg_role_test1', 'rg_role_test2');
-- We should see rg_role_test1, but usename will report the session user and not the current user for the query
0: SELECT usename, rsgname, query FROM pg_stat_activity WHERE rsgname IN ('rg_role_test1', 'rg_role_test2');

-- Terminate the function
0: SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE query = 'SELECT rg_run_as_secd();';
1<:
1q:

-- Test with the non-default gp_resource_group_assignment_user=authenticated, to anchor
-- resource group assignment to the authenticated user.
!\retcode gpconfig -c gp_resource_group_assignment_user -v authenticated --skipvalidation;
!\retcode gpstop -u;

--
-- SET ROLE
--

-- Explicit transaction
1: SET ROLE rg_role_test_role1;
1: BEGIN;
-- Implicit transaction
2: SET ROLE rg_role_test_role2;
2&: SELECT pg_sleep(10);
-- We should see 0 running in rg_role_test1 or rg_role_test2 since both are running as the authenticated user, tied to admin_group
0: SELECT groupname, num_running FROM gp_toolkit.gp_resgroup_status WHERE groupname IN ('rg_role_test1', 'rg_role_test2');
-- We should see 2 in admin_group
0: SELECT usename, rsgname, query FROM pg_stat_activity WHERE rsgname IN ('admin_group') and pid <> pg_backend_pid();
0: SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE query = 'SELECT pg_sleep(10);';
1: END;
1q:
2<:
2q:

--
-- SET SESSION AUTHORIZATION
--
-- Explicit transaction
1: SET SESSION AUTHORIZATION rg_role_test_role1;
1: BEGIN;
-- Implicit transaction
2: SET SESSION AUTHORIZATION rg_role_test_role2;
2&: SELECT pg_sleep(10);
-- We should see 0 running in rg_role_test1 or rg_role_test2 since both are running as the authenticated user, tied to admin_group
0: SELECT groupname, num_running FROM gp_toolkit.gp_resgroup_status WHERE groupname IN ('rg_role_test1', 'rg_role_test2');
-- We should see 2 in admin_group
0: SELECT usename, rsgname, query FROM pg_stat_activity WHERE rsgname IN ('admin_group') and pid <> pg_backend_pid();
0: SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE query = 'SELECT pg_sleep(10);';
1: END;
1q:
2<:
2q:

--
-- Executing a SECURITY DEFINER function
--


1: SET ROLE rg_role_test_role2;
1&: SELECT rg_run_as_secd();

-- Since the authenticated user is used for resource group assignment for the above
-- statements, the resource group assigned will be admin_group not rg_role_test2

-- We should see 0 running in rg_role_test1 or rg_role_test2 since it is running as the authenticated user, tied to admin_group
0: SELECT groupname, num_running FROM gp_toolkit.gp_resgroup_status WHERE groupname IN ('rg_role_test1', 'rg_role_test2');
-- We should see 1 in admin_group
0: SELECT usename, rsgname, query FROM pg_stat_activity WHERE rsgname IN ('admin_group') and pid <> pg_backend_pid();

-- Terminate the function
0: SELECT pg_cancel_backend(pid) FROM pg_stat_activity WHERE query = 'SELECT rg_run_as_secd();';
1<:
1q:

-- Cleanup
!\retcode gpconfig -r gp_resource_group_assignment_user --skipvalidation;
!\retcode gpstop -u;
0: DROP FUNCTION rg_run_as_secd();
0: DROP ROLE rg_role_test_role1;
0: DROP ROLE rg_role_test_role2;
0: DROP RESOURCE GROUP rg_role_test1;
0: DROP RESOURCE GROUP rg_role_test2;
