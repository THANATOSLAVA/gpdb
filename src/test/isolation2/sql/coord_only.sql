CREATE TABLE coord_only_conc_heap(i int) DISTRIBUTED MASTER ONLY;

INSERT INTO coord_only_conc_heap SELECT generate_series(1, 5);

1:BEGIN;
1:UPDATE coord_only_conc_heap SET i = 2 WHERE i = 1;

-- shouldn't block
2:DELETE FROM coord_only_conc_heap WHERE i = 3;
2:UPDATE coord_only_conc_heap SET i = 50 WHERE i = 4;

1:ABORT;
