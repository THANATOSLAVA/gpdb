--
-- Test basic install/upgrade/etc. of gp_check_functions
--

create extension gp_check_functions;
drop extension gp_check_functions;

-- install the initial version and update to the latest
create extension gp_check_functions version '1.0.0';
alter extension gp_check_functions update;
