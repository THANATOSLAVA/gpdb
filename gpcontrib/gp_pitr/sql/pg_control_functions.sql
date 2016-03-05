CREATE EXTENSION gp_pitr;

SELECT count(*) FROM pg_control_system();

SELECT count(*) FROM pg_control_checkpoint();

SELECT count(*) FROM pg_control_recovery();

SELECT count(*) FROM pg_control_init();
