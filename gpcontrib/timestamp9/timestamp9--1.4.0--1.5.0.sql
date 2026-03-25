-- Move timestamp9_ntz btree opclass from integer_ops to datetime_ops.
-- timestamp9_ntz is semantically a datetime type and shares ordering
-- semantics with date/timestamp, so it belongs in datetime_ops to
-- enable cross-type opfamily membership checks.

DROP OPERATOR CLASS btree_timestamp9_ntz_ops USING btree;

CREATE OPERATOR CLASS btree_timestamp9_ntz_ops
DEFAULT FOR TYPE timestamp9_ntz USING btree FAMILY datetime_ops AS
	OPERATOR 1 <,
	OPERATOR 2 <=,
	OPERATOR 3 =,
	OPERATOR 4 >=,
	OPERATOR 5 >,
	FUNCTION 1 bt_timestamp9_ntz_cmp(timestamp9_ntz, timestamp9_ntz);
