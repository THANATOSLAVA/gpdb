-- Test libpq interface
--
-- Purpose: Test that libpq interfaces return expected output. Because libpq at
-- its core is a C interface, the guts of this test is defined inside of
-- libpq_interface_test.c.

--
-- Oid of VIEW across runs won't match. So, libpq_interface_test translates
-- oids back into relation names.

CREATE VIEW my_const_view AS SELECT 42 AS col;
CREATE VIEW my_tvf_view AS SELECT generate_series(1, 3) AS col;

\! ./libpq_interface_test dbname=regression;
