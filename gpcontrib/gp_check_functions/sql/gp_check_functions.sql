--
-- Test basic install/upgrade/etc. of gp_check_functions
--

create extension gp_check_functions;
drop extension gp_check_functions;

-- Install the earliest full version and update to the latest.
create extension gp_check_functions version '1.2';
-- This currently does not update anything as we don't have any newer version.
-- Just placing here for future updates. When we have that, we would see no NOTICE
-- of "version of extension "gp_check_functions" is already installed".
alter extension gp_check_functions update;
