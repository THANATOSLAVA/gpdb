-- This test suite exercises ORCA's extended constraint framework, which
-- recognizes scalar expressions (e.g. a+1, a::bigint) as constrainable
-- entities via phantom column references.
--
-- Each test group pairs EXPLAIN with SELECT to verify both plan shape
-- and result correctness.  The planner (optimizer=off) output serves as
-- the golden standard for correctness.
--
-- The GUC optimizer_expression_constraints gates phantom colref creation.

-- start_ignore
drop schema if exists expr_constraint cascade;
-- end_ignore

create schema expr_constraint;
set search_path = expr_constraint;
set optimizer_trace_fallback = on;
set datestyle = 'ISO, MDY';
-- start_ignore
set optimizer_expression_constraints=on;
-- end_ignore

----------------------------------------------------------------------
-- SETUP
----------------------------------------------------------------------

-- Note: column c is text but is populated with stringified integers to allow
-- safe runtime evaluation of `c::int`.
create table t_int_text (a int, b int, c text) distributed by (a);
insert into t_int_text select i, i % 10, i::text from generate_series(1, 100) i;
insert into t_int_text values (null, 0, '0');
insert into t_int_text values (null, null, null);
insert into t_int_text values (-5, 5, '-5');
insert into t_int_text values (-1, 1, '-1');
insert into t_int_text values (0, 0, '0');
insert into t_int_text values (4, 4, '4');
insert into t_int_text values (4, 6, '4');
insert into t_int_text values (5, 5, '5');

create table t_int2 (a int, b int) distributed by (a);
insert into t_int2 select i, i % 5 from generate_series(1, 50) i;
insert into t_int2 values (null, null);
insert into t_int2 values (5, 0);  -- duplicate at key value 5

create table t_int3 (a int, b int) distributed by (a);
insert into t_int3 select i, i % 7 from generate_series(1, 70) i;
insert into t_int3 values (null, null);
insert into t_int3 values (0, 0);
insert into t_int3 values (-1, 1);

create table t_numeric (a numeric, b int) distributed by (a);
insert into t_numeric select i * 1.5, i from generate_series(1, 50) i;
insert into t_numeric values (null, null);
insert into t_numeric values (7.5, 999);  -- duplicate at a=7.5

create table t_varchar (a varchar(20), b int) distributed by (a);
insert into t_varchar select 'val' || i, i from generate_series(1, 30) i;
insert into t_varchar values ('  val5', 99);  -- leading spaces
insert into t_varchar values ('VAL5', 98);    -- uppercase

-- range-partitioned by int
create table pt_range_int (a int, b int)
partition by range (a)
(partition p1 start (1) end (10),
 partition p2 start (10) end (20),
 partition p3 start (20) end (30),
 default partition pdefault);
insert into pt_range_int select i, i % 5 from generate_series(1, 35) i;

-- range-partitioned by int across negative and positive ranges
-- (used to expose non-order-preserving casts like int -> oid where
-- (-x)::oid wraps to a huge positive value)
create table pt_range_int_neg_pos (a int, b int)
partition by range (a)
(partition p_neg start (-10) end (0),
 partition p_pos start (0) end (10),
 default partition pdefault);
insert into pt_range_int_neg_pos values (-5, 1), (5, 2);

-- range-partitioned by date
create table pt_range_date (a date, b int)
partition by range (a)
(partition p2023 start ('2023-01-01'::date) end ('2024-01-01'::date),
 partition p2024 start ('2024-01-01'::date) end ('2025-01-01'::date),
 partition p2025 start ('2025-01-01'::date) end ('2026-01-01'::date),
 default partition pdefault);
insert into pt_range_date select '2023-06-15'::date + (i * interval '1 month'), i
from generate_series(0, 30) i;

-- text-partitioned table (for bpchar semantics tests)
create table pt_list_text (a text, b int)
partition by list (a)
(partition p_a values ('a'),
 partition p_a_space values ('a '),
 partition p_b values ('b'),
 partition p_c values ('c'),
 default partition pdefault);
insert into pt_list_text values ('a', 1), ('a ', 2), ('b', 3), ('c', 4);

-- tables for cast/type mismatch tests
create table t_bigint (a bigint) distributed by (a);
insert into t_bigint select i from generate_series(1, 20) i;
insert into t_bigint values (null);

create table t_text (a text) distributed by (a);
insert into t_text select i::text from generate_series(1, 10) i;

analyze t_int_text;
analyze t_int2;
analyze t_int3;
analyze t_numeric;
analyze t_varchar;
analyze pt_range_int;
analyze pt_range_int_neg_pos;
analyze pt_range_date;
analyze pt_list_text;
analyze t_bigint;
analyze t_text;

----------------------------------------------------------------------
-- GROUP 1: Scalar expression types — comparison operators (CScalarCmp)
----------------------------------------------------------------------

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 = 5
-- Will infer t2.b = 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 = 5;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 = 5;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 < 3
-- Will infer t2.b < 3
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 < 3;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 < 3;

-- Equivalence: None (multi-column expression)
-- Constraint: None (multi-column expression)
-- Will infer: Nothing
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + t1.b = t2.b where t1.a + t1.b >= 15;
select * from t_int_text t1 join t_int2 t2 on t1.a + t1.b = t2.b where t1.a + t1.b >= 15;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 <> 5
-- Will infer t2.b <> 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 <> 5;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 <> 5;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 > 5 AND t1.a + 1 < 10
-- Will infer t2.b > 5 AND t2.b < 10
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 > 5 and t1.a + 1 < 10;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 > 5 and t1.a + 1 < 10;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 > 3 AND t1.a + 1 < 7 AND t1.a + 1 <> 5
-- Will infer t2.b > 3 AND t2.b < 7 AND t2.b <> 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 > 3 and t1.a + 1 < 7 and t1.a + 1 <> 5;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 > 3 and t1.a + 1 < 7 and t1.a + 1 <> 5;

-- Constraint: t1.a + 1 = 5 AND t1.a + 1 = 10 => Contradiction
explain (costs off) select * from t_int_text where a + 1 = 5 and a + 1 = 10;
select * from t_int_text where a + 1 = 5 and a + 1 = 10;

-- Equivalence: {t1.a+1, t2.a}
-- Constraint: t2.a <= 5
-- Will infer: t1.a + 1 <= 5 pushed down to t1 scan
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.a where t2.a <= 5;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.a where t2.a <= 5;

-- Equivalence: {(t1.a+1)*2, t2.a} (deeper phantom hierarchy)
-- Constraint: t2.a = 20
-- Will infer: (t1.a + 1) * 2 = 20 pushed down to t1 scan
explain (costs off) select * from t_int_text t1 join t_int2 t2 on (t1.a + 1) * 2 = t2.a where t2.a = 20;
select * from t_int_text t1 join t_int2 t2 on (t1.a + 1) * 2 = t2.a where t2.a = 20;

-- Equivalence: {t1.a+1, t2.a+1} (phantom = phantom)
-- Constraint: t2.a + 1 = 5
-- Will infer: t1.a + 1 = 5 pushed down to t1's scan
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.a + 1 where t2.a + 1 = 5;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.a + 1 where t2.a + 1 = 5;

-- Multi-column expression in join: (a + b) -- no phantom
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + t1.b = t2.a where t2.a = 5;
select * from t_int_text t1 join t_int2 t2 on t1.a + t1.b = t2.a where t2.a = 5;

-- Equivalence: {t1.a + 1, t2.a + 1}  (self-join)
-- Constraint: t2.a + 1 = 5
-- Will infer: t1.a + 1 = 5 pushed down to t1's scan
explain (costs off) select * from t_int_text t1 join t_int_text t2 on t1.a + 1 = t2.a + 1 where t2.a + 1 = 5;
select * from t_int_text t1 join t_int_text t2 on t1.a + 1 = t2.a + 1 where t2.a + 1 = 5;

-- Equivalence: {t1.a + 1, t2.a, t3.a::bigint}
-- Constraint: t2.a < 5
-- Will infer: t1.a + 1 < 5 pushed down to t1's scan, t3.a::bigint < 5
--            pushed down to t3's scan
explain (costs off) select * from t_int_text t1
  join t_int2 t2 on t1.a + 1 = t2.a
  join t_int3 t3 on t2.a = t3.a::bigint
  where t2.a < 5;
select * from t_int_text t1
  join t_int2 t2 on t1.a + 1 = t2.a
  join t_int3 t3 on t2.a = t3.a::bigint
  where t2.a < 5;

-- Equivalence: {t1.a + 1, t2.a}  (LEFT JOIN)
-- Constraint: t1.a + 1 < 5  (filter on the outer side)
-- Will infer: t2.a < 5 pushed down to t2's scan. However, since the filter is
-- on the outer side, the outer join can NOT be converted to inner join.
explain (costs off) select * from t_int_text t1 left join t_int2 t2 on t1.a + 1 = t2.a where t1.a + 1 < 5;
select * from t_int_text t1 left join t_int2 t2 on t1.a + 1 = t2.a where t1.a + 1 < 5;

-- Equivalence: {t1.a, t2.b}
-- Constraint: t2.b + 1 > 4  (on a phantom of the equiv member t2.b)
-- Will infer: t1.a + 1 > 4 pushed down to t1's scan.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a = t2.b where t2.b + 1 > 4;
select * from t_int_text t1 join t_int2 t2 on t1.a = t2.b where t2.b + 1 > 4;

-- Equivalence: {t1.a + 1, t2.b}
-- Constraint: t2.b + 3 < 5 AND t2.b - 2 > -3  (two phantoms of t2.b)
-- Will infer: (t1.a + 1) + 3 < 5 AND (t1.a + 1) - 2 > -3 pushed down to t1's
-- scan.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t2.b + 3 < 5 and t2.b - 2 > -3;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t2.b + 3 < 5 and t2.b - 2 > -3;

----------------------------------------------------------------------
-- GROUP 2: Scalar expression types — IS DISTINCT FROM (CScalarIDF)
----------------------------------------------------------------------
-- IS DISTINCT FROM is like <> but treats NULLs as equal values. The
-- key difference: IDF considers NULL IDF 5 => true, while NULL <> 5
-- => NULL (which filters out the row).

-- Constraint: t1.a + 1 IDF 5 AND t1.a + 1 = 5 => Contradiction
-- (For NULL tuples: NULL IDF 5 (TRUE) AND NULL = 5 (NULL) => FALSE)
explain (costs off) select * from t_int_text t1 where t1.a + 1 is distinct from 5 and t1.a + 1 = 5;
select * from t_int_text t1 where t1.a + 1 is distinct from 5 and t1.a + 1 = 5;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 IS DISTINCT FROM 5 AND t1.a + 1 > 3
-- Will infer: t2.b IS DISTINCT FROM 5 AND t2.b > 3
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 is distinct from 5 and t1.a + 1 > 3;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 is distinct from 5 and t1.a + 1 > 3;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 IS DISTINCT FROM NULL AND t1.a + 1 > 3 => t1.a + 1 > 3
-- Will infer: t2.b > 3
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 is distinct from null and t1.a + 1 > 3;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 is distinct from null and t1.a + 1 > 3;

-- Equivalence: {t2.b, t1.a+1} => t1.a + 1 IS NOT NULL
-- Constraint: t1.a + 1 IS DISTINCT FROM 5 AND t1.a + 1 is NULL (AND t1.a + 1 IS NOT NULL) => Contradiction
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 is distinct from 5 and t1.a + 1 is null;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 is distinct from 5 and t1.a + 1 is null;

----------------------------------------------------------------------
-- GROUP 3: Scalar expression types — array comparison (CScalarArrayCmp)
----------------------------------------------------------------------
-- IN and NOT IN on expressions. The constraint framework derives a
-- disjunction of point intervals for IN, and a conjunction of
-- negated intervals for NOT IN.
--
-- The optimizer_array_constraints GUC controls whether array constraints
-- are expanded into disjunctions/conjunctions of intervals.

-- Baseline (OFF)
set optimizer_array_constraints = off;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 = 5 OR t1.a + 1 = 10 OR t1.a + 1 = 15
-- Will infer: t2.b = 5 OR t2.b = 10 OR t2.b = 15
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5, 10, 15);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5, 10, 15);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 < 5 OR (t1.a + 1 > 5 AND t1.a + 1 < 10) OR (t1.a + 1 > 10 AND t1.a + 1 < 15) OR t1.a + 1 > 15
-- Will infer: t2.b < 5 OR (t2.b > 5 AND t2.b < 10) OR (t2.b > 10 AND t2.b < 15) OR t2.b > 15
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 not in (5, 10, 15);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 not in (5, 10, 15);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 = 5::bigint OR t1.a + 1 = 10::bigint OR t1.a + 1 = 15::bigint
-- Will infer: t2.b = 5::bigint OR t2.b = 10::bigint OR t2.b = 15::bigint
-- The constant values are cast to bigint. Since int4 and int8 share the
-- integer btree opfamily, the constraint derived from t1.a + 1 is used
-- to infer a predicate on t2.b.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5::bigint, 10::bigint, 15::bigint);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5::bigint, 10::bigint, 15::bigint);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: (t1.a + 1)::numeric = 5.0 OR (t1.a + 1)::numeric = 10.0 OR (t1.a + 1)::numeric = 15.0
-- Will infer: NO INFERENCE
-- The constant values are cast to numeric. The equivalence is built between t1.a + 1
-- and t2.b, but the constraint is built on (t1.a + 1)::numeric. There are two
-- phantoms here. Since we only trace phantoms to their base column, instead of
-- another phantom column, we aren't able to derive a constraint on t2.b.
-- Thus, NO inference will occur.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5.0::numeric, 10.0::numeric, 15.0::numeric);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5.0::numeric, 10.0::numeric, 15.0::numeric);

-- GUC ON
set optimizer_array_constraints = on;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 in (5, 10, 15)
-- Will infer: t2.b in (5, 10, 15)
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5, 10, 15);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5, 10, 15);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 not in (5, 10, 15)
-- Will infer: t2.b not in (5, 10, 15)
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 not in (5, 10, 15);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 not in (5, 10, 15);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 in (5::bigint, 10::bigint, 15::bigint)
-- Will infer: t2.b in (5::bigint, 10::bigint, 15::bigint)
-- The constant values are cast to bigint. Since int4 and int8 share the
-- integer btree opfamily, the constraint derived from t1.a + 1 is used
-- to infer a predicate on t2.b.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5::bigint, 10::bigint, 15::bigint);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5::bigint, 10::bigint, 15::bigint);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: (t1.a + 1)::numeric in (5.0, 10.0, 15.0)
-- Will infer: NO INFERENCE
-- The constant values are cast to numeric. The equivalence is built between t1.a + 1
-- and t2.b, but the constraint is built on (t1.a + 1)::numeric. There are two
-- phantoms here. Since we only trace phantoms to their base column, instead of
-- another phantom column, we aren't able to derive a constraint on t2.b.
-- Thus, NO inference will occur.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5.0::numeric, 10.0::numeric, 15.0::numeric);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 in (5.0::numeric, 10.0::numeric, 15.0::numeric);

-- Restore GUC
reset optimizer_array_constraints;

----------------------------------------------------------------------
-- GROUP 4: Scalar expression types — boolean operators (CScalarBoolOp)
----------------------------------------------------------------------

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: NOT (t1.a + 1 > 5) => t1.a + 1 <= 5
-- Will infer: t2.b <= 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where not (t1.a + 1 > 5);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where not (t1.a + 1 > 5);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 = 5 OR t1.a + 1 = 10
-- Will infer: t2.b = 5 OR t2.b = 10
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 = 5 or t1.a + 1 = 10;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 = 5 or t1.a + 1 = 10;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 >= 5 AND t1.a + 1 <= 10
-- Will infer: t2.b >= 5 AND t2.b <= 10
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 >= 5 and t1.a + 1 <= 10;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where t1.a + 1 >= 5 and t1.a + 1 <= 10;

-- AND with multiple phantoms on the same base column: groups children by phantom colref
-- Equivalence: {t2.b, t1.a+1}, {t3.b, t1.a*2}
-- Constraint: 5 < t1.a+1 < 11, 2 < t1.a*2 < 20
-- Will infer: t2.b > 5 AND t2.b < 11 AND t3.b < 20 AND t3.b > 2
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b join t_int3 t3 on t1.a * 2 = t3.b where (t1.a + 1 > 5) and (t1.a * 2 < 20) and (t1.a + 1 < 11) and (t1.a * 2 > 2);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b join t_int3 t3 on t1.a * 2 = t3.b where (t1.a + 1 > 5) and (t1.a * 2 < 20) and (t1.a + 1 < 11) and (t1.a * 2 > 2);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: FALSE (AND with false child is contradiction)
-- Will infer: false
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where (t1.a + 1 = 5) and false;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where (t1.a + 1 = 5) and false;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 = 5 (TRUE child is skipped in AND)
-- Will infer: t2.b = 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where (t1.a + 1 = 5) and true;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where (t1.a + 1 = 5) and true;

-- OR with multiple phantoms on the same base column: groups children by phantom colref
-- Disjunction across different phantom colrefs disqualifies per-column interval.
-- Equivalence: {t2.b, t1.a+1}, {t3.b, t1.a*2}
-- Constraint: NO CONSTRAINT
-- Will infer: NO INFERENCE
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b join t_int3 t3 on t1.a * 2 = t3.b where (t1.a + 1 > 5) or (t1.a * 2 < 20);
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b join t_int3 t3 on t1.a * 2 = t3.b where (t1.a + 1 > 5) or (t1.a * 2 < 20);

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: t1.a + 1 = 5 (FALSE child is skipped in OR)
-- Will infer: t2.b = 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where (t1.a + 1 = 5) or false;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where (t1.a + 1 = 5) or false;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: NO CONSTRAINT (TRUE child makes OR unbounded)
-- Will infer: NO INFERENCE
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where (t1.a + 1 = 5) or true;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where (t1.a + 1 = 5) or true;

-- Equivalence: {t2.b, t1.a+1}
-- Constraint: FALSE (all OR children are false)
-- Will infer: false
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where false or false;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.b where false or false;

-- Equivalence: {t1.a, t2.a}
-- constraint: t1.a + 1 = 5, t1.a * 2 = 8 (potentially => t1.a = 4)
-- Will infer: t1.a + 1 = 5 AND t1.a * 2 = 8 (potentially => t2.a = 4)
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a = t2.a where t1.a + 1 = 5 and t1.a * 2 = 8;
select * from t_int_text t1 join t_int2 t2 on t1.a = t2.a where t1.a + 1 = 5 and t1.a * 2 = 8;

-- constraint: t1.a + 1 = 5, t1.a * 2 = 20 (potentially => Contradiction: false filter) 
explain (costs off) select * from t_int_text where a + 1 = 5 and a * 2 = 20;
select * from t_int_text where a + 1 = 5 and a * 2 = 20;

-- Equivalence: {t1.a+1, t2.a}
-- Constraint: t1.a + 1 > 5, t2.a < 10
-- Will infer: t2.a > 5 AND t1.a + 1 < 10 (interval narrowing to intersection)
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.a where t1.a + 1 > 5 and t2.a < 10;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.a where t1.a + 1 > 5 and t2.a < 10;

-- Equivalence: {t1.a+1, t2.a}
-- Constraint: t1.a + 1 = 5, t2.a = 10 (5 ≠ 10 via equivalence class)
-- Will infer: false (contradiction)
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.a where t1.a + 1 = 5 and t2.a = 10;
select * from t_int_text t1 join t_int2 t2 on t1.a + 1 = t2.a where t1.a + 1 = 5 and t2.a = 10;

----------------------------------------------------------------------
-- GROUP 5: Scalar expression types — cast (CScalarCast)
----------------------------------------------------------------------

-- Implicit cast int4 -> int8, same btree opfamily 1976, no phantom
-- Equivalence: {t2.a, t1.a}
-- Constraint: t1.a > 95
-- Will infer: t2.a > 95
explain (costs off) select * from t_int_text t1 join t_bigint t2 on t1.a = t2.a where t1.a > 95;

-- Implicit cast int4 -> numeric, different opfamily, creates phantom
-- Equivalence: {t2.a, t1.a::numeric}
-- Constraint: t1.a::numeric = 5.0
-- Will infer: t2.a = 5.0
explain (costs off) select * from t_int_text t1 join t_numeric t2 on t1.a = t2.a where t1.a = 5.0;
select * from t_int_text t1 join t_numeric t2 on t1.a = t2.a where t1.a = 5.0;

-- Explicit cast int4 -> text, different opfamily, creates phantom
-- Equivalence: {t2.a, t1.a::text}
-- Constraint: t1.a::text = '5'
-- Will infer: t2.a = '5'
explain (costs off) select * from t_int_text t1 join t_text t2 on t1.a::text = t2.a where t1.a::text = '5';
select * from t_int_text t1 join t_text t2 on t1.a::text = t2.a where t1.a::text = '5';

-- Implicit cast varchar -> text, same opfamily, no phantom
-- Equivalence: {t2.a, t1.a}
-- Constraint: t1.a = 'val5'
-- Will infer: t2.a = 'val5'
explain (costs off) select * from t_varchar t1 join t_text t2 on t1.a = t2.a where t1.a = 'val5';
select * from t_varchar t1 join t_text t2 on t1.a = t2.a where t1.a = 'val5';

-- Explicit cast text -> varchar (internally still handled as varchar -> text), same opfamily, no phantom
-- Equivalence: {t2.a, t1.a}
-- Constraint: t2.a = 'val5'
-- Will infer: t1.a = 'val5'
-- Note: t1's filter shows the predicate twice. One copy comes from constraint-
-- framework inference across the equivalence class; the other comes from the
-- column/const replacement rewrite (PexprReplaceColWithConst) substituting
-- t2.a = 'val5' directly into the join condition. We don't dedup the two right now.
explain (costs off) select * from t_varchar t1 join t_text t2 on t1.a = t2.a::varchar where t2.a = 'val5';
select * from t_varchar t1 join t_text t2 on t1.a = t2.a::varchar where t2.a = 'val5';

----------------------------------------------------------------------
-- GROUP 6: Scalar expression types — function (CScalarFunc)
----------------------------------------------------------------------
-- Non-volatile functions are safe for phantom derivation.

-- Equivalence: {abs(t1.a), t2.b}
-- Constraint: abs(t1.a) = 5
-- Will infer: t2.b = 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on abs(t1.a) = t2.b where abs(t1.a) = 5;
select * from t_int_text t1 join t_int2 t2 on abs(t1.a) = t2.b where abs(t1.a) = 5;

-- Equivalence: {abs(t1.a+1), t2.b}
-- Constraint: t2.b < 5
-- Will infer: abs(t1.a + 1) < 5 pushed down to t1 scan
explain (costs off) select * from t_int_text t1 join t_int2 t2 on abs(t1.a + 1) = t2.b where t2.b < 5;
select * from t_int_text t1 join t_int2 t2 on abs(t1.a + 1) = t2.b where t2.b < 5;

-- User-defined stable function (could be immutable, but declared stable to
-- verify that stable volatility is also eligible for phantom derivation).
create function expr_constraint.stable_double(x int) returns int as $$
  select x * 2;
$$ language sql stable;

-- Equivalence: {stable_double(t1.a), t2.b}
-- Constraint: stable_double(t1.a) = 5
-- Will infer: t2.b = 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on stable_double(t1.a) = t2.b where stable_double(t1.a) = 5;
select * from t_int_text t1 join t_int2 t2 on stable_double(t1.a) = t2.b where stable_double(t1.a) = 5;

-- User-defined stable function that reads from a reference table, exercising
-- a genuinely stable (not secretly volatile) function with table access.
create table t_lookup (key int, val int) distributed by (key);
insert into t_lookup values (1, 10), (2, 20), (3, 30), (4, 40), (5, 50);

create function expr_constraint.stable_lookup(x int) returns int as $$
  select val from expr_constraint.t_lookup where key = x;
$$ language sql stable;

-- Equivalence: {stable_lookup(t1.a), t2.b}
-- Constraint: stable_lookup(t1.a) < 5
-- Will infer: t2.b < 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on stable_lookup(t1.a) = t2.b where stable_lookup(t1.a) < 5;
-- Expected to error out at execution time with "function cannot execute on a
-- QE slice because it accesses relation ...". This is a GPDB dispatch
-- limitation: a SQL function whose body reads a distributed user table cannot
-- be evaluated on a QE slice. It is unrelated to the constraint framework and
-- does not affect the optimizer behavior we are exercising here.
select * from t_int_text t1 join t_int2 t2 on stable_lookup(t1.a) = t2.b where stable_lookup(t1.a) < 5;

-- Comparison: same function declared volatile. The constraint should NOT be
-- inferred onto t2.b because volatile functions are not eligible for phantom
-- constraint propagation.
-- The SELECT below errors out for the same QE-dispatch reason as the stable
-- variant above. Use the EXPLAIN to verify that t2.b carries no inferred
-- filter (the volatility guard kicks in correctly).
create function expr_constraint.volatile_lookup(x int) returns int as $$
  select val from expr_constraint.t_lookup where key = x;
$$ language sql volatile;

explain (costs off) select * from t_int_text t1 join t_int2 t2 on volatile_lookup(t1.a) = t2.b where volatile_lookup(t1.a) < 5;
select * from t_int_text t1 join t_int2 t2 on volatile_lookup(t1.a) = t2.b where volatile_lookup(t1.a) < 5;

-- Comparison pair that mirrors the stable_lookup / volatile_lookup tests but
-- uses self-contained function bodies (no table access), so the SELECTs
-- execute and we can observe end-to-end behavior.
--
-- Note on language choice: we deliberately declare volatile_inline as
-- plpgsql, not sql. A trivial single-statement `language sql` body like
-- `select x * 10` is eligible for Postgres' SQL function inliner
-- (inline_function), which substitutes the body into the calling query at
-- parse/rewrite time *regardless* of the volatility marker. If we used
-- `language sql volatile` here, ORCA would never see a volatile_inline()
-- call -- it would already have been replaced with `t1.a * 10`, a
-- deterministic expression that cheerfully participates in phantom
-- propagation. plpgsql functions are not inlined, so the function call
-- survives into the optimizer and the volatility guard actually has
-- something to reject. stable_inline stays as `language sql` because for
-- the stable case the inliner's behavior and the optimizer's behavior
-- agree -- both let the inferred predicate through.
create function expr_constraint.stable_inline(x int) returns int as $$
  select x * 10;
$$ language sql stable;

create function expr_constraint.volatile_inline(x int) returns int as $$
begin
  return x * 10;
end;
$$ language plpgsql volatile;

-- Equivalence: {stable_inline(t1.a), t2.b}
-- Constraint: stable_inline(t1.a) < 5
-- Will infer: t2.b < 5
explain (costs off) select * from t_int_text t1 join t_int2 t2 on stable_inline(t1.a) = t2.b where stable_inline(t1.a) < 5;
select * from t_int_text t1 join t_int2 t2 on stable_inline(t1.a) = t2.b where stable_inline(t1.a) < 5;

-- Volatile variant: same query shape, but no constraint should be inferred
-- onto t2.b. Because volatile_inline is plpgsql, the call survives into
-- ORCA, and the volatility guard rejects it as ineligible for phantom
-- propagation, so t2.b carries no inferred filter.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on volatile_inline(t1.a) = t2.b where volatile_inline(t1.a) < 5;
select * from t_int_text t1 join t_int2 t2 on volatile_inline(t1.a) = t2.b where volatile_inline(t1.a) < 5;

----------------------------------------------------------------------
-- GROUP 7: Excluded operators — no phantom creation
----------------------------------------------------------------------
-- These expressions don't create phantoms. We verify they don't cause crashes or incorrect inferences.

-- CASE
explain (costs off) select * from t_int_text t1 join t_int2 t2 on (case when t1.b > 5 then t1.a else t1.b end) = t2.b where (case when t1.b > 5 then t1.a else t1.b end) = 10;

-- COALESCE
explain (costs off) select * from t_int_text t1 join t_int2 t2 on coalesce(t1.a, t1.b) = t2.b where coalesce(t1.a, t1.b) = 5;
select * from t_int_text t1 join t_int2 t2 on coalesce(t1.a, t1.b) = t2.b where coalesce(t1.a, t1.b) = 5;

-- Subquery
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a = t2.b where t1.a = (select max(a) from t_int3);

----------------------------------------------------------------------
-- GROUP 8: Computed column and phantom column overlap
----------------------------------------------------------------------

-- Currently we don't merge the computed colref with the phantom colref even though
-- the underlying expressions are identical, so the following contradiction is not detected
-- and both filters are applied independently.
-- Equivalence: {sub.expr (computed colref), t2.b}
-- Constraints: a + 1 = 3, sub.expr = 5 (potentially => Contradiction: false filter)
-- Will infer: t2.b = 5
explain (costs off) select * from (select a + 1 as expr, b from t_int_text where a + 1 = 3) sub join t_int2 t2 on sub.expr = t2.b where sub.expr = 5;
select * from (select a + 1 as expr, b from t_int_text where a + 1 = 3) sub join t_int2 t2 on sub.expr = t2.b where sub.expr = 5;

----------------------------------------------------------------------
-- GROUP 9: Partition pruning
----------------------------------------------------------------------

-- Predicate: a::bigint between 5 and 15
-- Will prune: int4 -> int8 cast lives in the integer btree opfamily
explain (costs off) select * from pt_range_int where a::bigint between 5 and 15;
select * from pt_range_int where a::bigint between 5 and 15;

-- Predicate: abs(a) = 5
-- Will NOT prune: abs() is not order-preserving
explain (costs off) select * from pt_range_int where abs(a) = 5;
select * from pt_range_int where abs(a) = 5;

-- Predicate: a::bpchar in ('a'::bpchar, 'b'::bpchar)
-- Will prune: cast in list-partitioned table is safe
explain (costs off) select * from pt_list_text where a::bpchar in ('a'::bpchar, 'b'::bpchar);
select * from pt_list_text where a::bpchar in ('a'::bpchar, 'b'::bpchar);

-- Predicate: a::bpchar::varchar::text in ('a', 'b')
-- Will NOT prune: currently we don't support pruning based on chained casts
-- that are not order-preserving, even though we should
explain (costs off) select * from pt_list_text where a::bpchar::varchar::text in ('a', 'b');
select * from pt_list_text where a::bpchar::varchar::text in ('a', 'b');

-- Predicate: a::timestamp::date::timestamp without time zone > '2025-06-01'
-- Will prune: each cast in the chain is order-preserving
explain (costs off) select * from pt_range_date where a::timestamp::date::timestamp without time zone > '2025-06-01';
select * from pt_range_date where a::timestamp::date::timestamp without time zone > '2025-06-01';

-- Predicate: a::oid = (-5)::oid
-- WRONG RESULTS: int -> oid is not order-preserving; (-5)::oid wraps to
-- 4294967291, so ORCA prunes p_neg as if the constant fell outside its
-- range
explain (costs off) select * from pt_range_int_neg_pos where a::oid = (-5)::oid;
select * from pt_range_int_neg_pos where a::oid = (-5)::oid;

-- Equivalence: {pt_range_int.a, t1.a}
-- Predicate: t1.a = 5
-- Will infer: pt_range_int.a = 5
-- Will prune using the inferred predicate
explain (costs off) select * from pt_range_int join t_int_text t1 on pt_range_int.a = t1.a where t1.a = 5;
select * from pt_range_int join t_int_text t1 on pt_range_int.a = t1.a where t1.a = 5;

-- Equivalence: {pt_range_int.a, t1.a + 1}
-- Predicate: t1.a = 4
-- Will infer pt_range_int.a = (4 + 1) through const replacement (PexprReplaceColWithConst)
-- Will NOT statically prune: inferred datum is an expression
explain (costs off) select * from pt_range_int join t_int_text t1 on pt_range_int.a = t1.a + 1 where t1.a = 4;
select * from pt_range_int join t_int_text t1 on pt_range_int.a = t1.a + 1 where t1.a = 4;

-- Equivalence: {pt_range_int.a, t2.a::int}
-- Predicate: t2.a::int = 5
-- Will infer: pt_range_int.a = 5
-- Will prune using the inferred predicate
explain (costs off) select * from pt_range_int join t_bigint t2 on pt_range_int.a = t2.a::int where t2.a::int = 5;
select * from pt_range_int join t_bigint t2 on pt_range_int.a = t2.a::int where t2.a::int = 5;

-- Equivalence: {t1.a - interval '1 day', t2.a + interval '1 day'}
-- Predicate: t1.a - interval '1 day' = '2024-06-14'::timestamp
-- Will infer: t2.a + interval '1 day' = '2024-06-14'
-- Will NOT prune: the inferred predicate is a scalar op expression on the
-- partition key, so static elimination cannot apply
explain (costs off) select * from pt_range_date t1 join pt_range_date t2 on t1.a - interval '1 day' = t2.a + interval '1 day' where t1.a - interval '1 day' = '2024-06-14'::timestamp;
select * from pt_range_date t1 join pt_range_date t2 on t1.a - interval '1 day' = t2.a + interval '1 day' where t1.a - interval '1 day' = '2024-06-14'::timestamp;

----------------------------------------------------------------------
-- GROUP 10: OR-to-IN conversion on expressions
----------------------------------------------------------------------

set optimizer_array_constraints = on;

-- Phantom: t1.a + 1
-- Constraint: t1.a + 1 = 5 OR t1.a + 1 = 10 OR t1.a + 1 = 15
-- Will convert to: t1.a + 1 IN (5, 10, 15)
explain (costs off) select * from t_int_text t1 where t1.a + 1 = 5 or t1.a + 1 = 10 or t1.a + 1 = 15;
select * from t_int_text t1 where t1.a + 1 = 5 or t1.a + 1 = 10 or t1.a + 1 = 15;

-- Phantoms: t1.a + 1, t1.a * 2
-- Constraint: t1.a + 1 = 5 OR t1.a + 1 = 10, t1.a * 2 = 15 OR t1.a * 2 = 25
-- Will convert to: t1.a + 1 IN (5, 10) OR t1.a * 2 IN (15, 25)
explain (costs off) select * from t_int_text t1 where t1.a + 1 = 5 or t1.a + 1 = 10 or t1.a * 2 = 15 or t1.a * 2 = 25;
select * from t_int_text t1 where t1.a + 1 = 5 or t1.a + 1 = 10 or t1.a * 2 = 15 or t1.a * 2 = 25;

-- Phantoms: t1.a + 1, t1.a * 2
-- Equivalence: {t1.a, t2.a}
-- Constraint: t1.a + 1 = 5 OR t1.a + 1 = 10, t1.a * 2 = 15
-- Will convert to: t1.a + 1 IN (5, 10)
-- t1.a * 2 = 15 stays as scalar cmp
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a = t2.a where t1.a + 1 = 5 or t1.a + 1 = 10 or t1.a * 2 = 15;
select * from t_int_text t1 join t_int2 t2 on t1.a = t2.a where t1.a + 1 = 5 or t1.a + 1 = 10 or t1.a * 2 = 15;

-- Phantom: t1.a + 1
-- Constraint: t1.a + 1 IN (5, 10) OR t1.a + 1 = 15
-- Will convert to: t1.a + 1 IN (5, 10, 15)
explain (costs off) select * from t_int_text t1 where t1.a + 1 in (5, 10) or t1.a + 1 = 15;
select * from t_int_text t1 where t1.a + 1 in (5, 10) or t1.a + 1 = 15;

reset optimizer_array_constraints;

----------------------------------------------------------------------
-- GROUP 11: Timestamp9
----------------------------------------------------------------------

-- start_ignore
create extension if not exists timestamp9;
-- end_ignore

-- range-partitioned by timestamp9_ntz (highest resolution: nanoseconds, no tz)
create table pt_range_ts9 (a timestamp9_ntz, b int)
distributed by (b)
partition by range (a)
(partition p_jan start ('2025-01-01 00:00:00.000000000'::timestamp9_ntz) end ('2025-02-01 00:00:00.000000000'::timestamp9_ntz),
 partition p_feb start ('2025-02-01 00:00:00.000000000'::timestamp9_ntz) end ('2025-03-01 00:00:00.000000000'::timestamp9_ntz),
 partition p_mar start ('2025-03-01 00:00:00.000000000'::timestamp9_ntz) end ('2025-04-01 00:00:00.000000000'::timestamp9_ntz),
 partition p_apr start ('2025-04-01 00:00:00.000000000'::timestamp9_ntz) end ('2025-05-01 00:00:00.000000000'::timestamp9_ntz),
 partition p_may start ('2025-05-01 00:00:00.000000000'::timestamp9_ntz) end ('2025-06-01 00:00:00.000000000'::timestamp9_ntz),
 partition p_jun start ('2025-06-01 00:00:00.000000000'::timestamp9_ntz) end ('2025-07-01 00:00:00.000000000'::timestamp9_ntz),
 default partition pdefault);

-- range-partitioned by timestamp (mid resolution)
create table pt_range_tstz (a timestamptz, b int)
distributed by (b)
partition by range (a)
(partition p_jan start ('2025-01-01 00:00:00+00'::timestamptz) end ('2025-02-01 00:00:00+00'::timestamptz),
 partition p_feb start ('2025-02-01 00:00:00+00'::timestamptz) end ('2025-03-01 00:00:00+00'::timestamptz),
 partition p_mar start ('2025-03-01 00:00:00+00'::timestamptz) end ('2025-04-01 00:00:00+00'::timestamptz),
 partition p_apr start ('2025-04-01 00:00:00+00'::timestamptz) end ('2025-05-01 00:00:00+00'::timestamptz),
 partition p_may start ('2025-05-01 00:00:00+00'::timestamptz) end ('2025-06-01 00:00:00+00'::timestamptz),
 partition p_jun start ('2025-06-01 00:00:00+00'::timestamptz) end ('2025-07-01 00:00:00+00'::timestamptz),
 default partition pdefault);
insert into pt_range_tstz select '2025-01-05 00:00:00+00'::timestamptz + (i * interval '10 days'), i
from generate_series(0, 18) i;

-- range-partitioned by date (lowest resolution)
create table pt_range_date_g11 (a date, b int)
distributed by (b)
partition by range (a)
(partition p_jan start ('2025-01-01'::date) end ('2025-02-01'::date),
 partition p_feb start ('2025-02-01'::date) end ('2025-03-01'::date),
 partition p_mar start ('2025-03-01'::date) end ('2025-04-01'::date),
 partition p_apr start ('2025-04-01'::date) end ('2025-05-01'::date),
 partition p_may start ('2025-05-01'::date) end ('2025-06-01'::date),
 partition p_jun start ('2025-06-01'::date) end ('2025-07-01'::date),
 default partition pdefault);
insert into pt_range_date_g11 select '2025-01-05'::date + (i * interval '10 days'), i
from generate_series(0, 18) i;

analyze pt_range_ts9;
analyze pt_range_tstz;
analyze pt_range_date_g11;

-- SPE based on ts9 -> date lossy cast.
explain (costs off) select * from pt_range_ts9 where a::date between '2025-02-01' and '2025-04-01';
select * from pt_range_ts9 where a::date between '2025-02-01' and '2025-04-01';

-- Resolution hierarchy used by the tests below (low -> high):
--   date  <  timestamp  <  timestamp9_ntz
--
-- A join "h.a = l.a" between two of these types lands in one of two
-- scenarios
--
--   (1) No native cross-type operator exists.  Postgres injects an
--       implicit (lossless) cast on the lower-res side, giving
--       equiv {high.a, low.a::high_res}.  A constraint on high.a can
--       be replayed against the equivalent low.a::high_res.
--       High -> low casts are not implicit; the user must specify those
--       and they are lossy.
--
--   (2) A native cross-type operator exists (e.g. date = timestamp).
--       No cast is injected; the equiv is {high.a, low.a} but the two
--       columns have different physical binary encodings.  ORCA only
--       manipulates the column side of a constraint and does not synthesise
--       the type conversion of the constraint itself.  Therefore, a
--       constraint on either column cannot be inferred for the other.
--
-- tstz -> ts9 implicit cast
-- Equiv {h.a, l.a::timestamp9_ntz}
-- Constraint on ts9 column
-- Inference fires on l.a::timestamp9_ntz. pt_range_tstz table pruned via the
-- order-preserving cast on the part key
explain (costs off) select * from
( select h.* from pt_range_ts9 h join pt_range_tstz l on h.a = l.a) t
where t.a between '2025-06-01'::timestamp9_ntz and '2025-07-01'::timestamp9_ntz;
select * from
( select h.* from pt_range_ts9 h join pt_range_tstz l on h.a = l.a) t
where t.a between '2025-06-01'::timestamp9_ntz and '2025-07-01'::timestamp9_ntz;

-- date vs tstz: native cross-type operator exists
-- Constraint on tstz column
-- Inference does NOT fire on date
explain (costs off) select * from
( select h.* from pt_range_tstz h join pt_range_date_g11 l on h.a = l.a) t
where t.a between '2025-06-01 00:00:00+00'::timestamptz and '2025-07-01 00:00:00+00'::timestamptz;
select * from
( select h.* from pt_range_tstz h join pt_range_date_g11 l on h.a = l.a) t
where t.a between '2025-06-01 00:00:00+00'::timestamptz and '2025-07-01 00:00:00+00'::timestamptz;

-- Three-level chain: date -> tstz -> ts9
--   tstz -> ts9: implicit cast
--   date vs tstz: native cross-type op
-- Constraint on the ts9 column propagates to tstz but stops there
explain (costs off) select * from
( select h.* from pt_range_ts9 h
    join pt_range_tstz m on h.a = m.a
    join pt_range_date_g11 d on m.a = d.a) t
where t.a between '2025-06-01' and '2025-07-01';
select * from
( select h.* from pt_range_ts9 h
    join pt_range_tstz m on h.a = m.a
    join pt_range_date_g11 d on m.a = d.a) t
where t.a between '2025-06-01' and '2025-07-01';

-- tstz -> ts9 implicit cast
-- Equiv {h.a, l.a::timestamp9_ntz}
-- Constraint on the tstz column l.a
-- ORCA does NOT synthesise cast on the constraint itself. No inference fires -- for the ts9 column
explain (costs off) select * from
( select l.* from pt_range_ts9 h join pt_range_tstz l on h.a = l.a) t
where t.a between '2025-06-01'::timestamp and '2025-07-01'::timestamp;
select * from
( select l.* from pt_range_ts9 h join pt_range_tstz l on h.a = l.a) t
where t.a between '2025-06-01'::timestamp and '2025-07-01'::timestamp;

-- date vs tstz: native cross-type op
-- Constraint on the date column
-- Inference does NOT fire on tstz
explain (costs off) select * from
( select l.* from pt_range_tstz h join pt_range_date_g11 l on h.a = l.a) t
where t.a between '2025-06-01'::date and '2025-07-01'::date;
select * from
( select l.* from pt_range_tstz h join pt_range_date_g11 l on h.a = l.a) t
where t.a between '2025-06-01'::date and '2025-07-01'::date;

-- User-written lossy cast
-- Equiv {h.a::date, l.a}
-- Constraint on l.a
-- Inference fires onto h.a::date
-- pt_range_ts9 table pruned via the lossy cast on the partition key
explain (costs off) select * from pt_range_ts9 h join pt_range_date_g11 l on h.a::date = l.a
where l.a between '2025-06-01'::date and '2025-07-01'::date;
select * from pt_range_ts9 h join pt_range_date_g11 l on h.a::date = l.a
where l.a between '2025-06-01'::date and '2025-07-01'::date;

-- User-written lossy cast
-- Equiv {h.a::date, l.a}
-- Constraint on h.a::date
-- Inference fires onto l.a and pt_range_date_g11 pruned
explain (costs off) select * from pt_range_ts9 h join pt_range_date_g11 l on h.a::date = l.a
where h.a::date between '2025-06-01'::date and '2025-07-01'::date;
select * from pt_range_ts9 h join pt_range_date_g11 l on h.a::date = l.a
where h.a::date between '2025-06-01'::date and '2025-07-01'::date;

-- User-written lossy cast
-- Equiv {h.a::date, l.a}
-- Constraint on h.a
-- Inference does NOT fire on l.a
explain (costs off) select * from pt_range_ts9 h join pt_range_date_g11 l on h.a::date = l.a
where h.a between '2025-06-01'::timestamp9_ntz and '2025-07-01'::timestamp9_ntz;
select * from pt_range_ts9 h join pt_range_date_g11 l on h.a::date = l.a
where h.a between '2025-06-01'::timestamp9_ntz and '2025-07-01'::timestamp9_ntz;

-- Subquery variant of the case above
explain (costs off) select * from
( select h.* from pt_range_ts9 h join pt_range_date_g11 l on h.a::date = l.a) t
where t.a between '2025-06-01'::timestamp9_ntz and '2025-07-01'::timestamp9_ntz;
select * from
( select h.* from pt_range_ts9 h join pt_range_date_g11 l on h.a::date = l.a) t
where t.a between '2025-06-01'::timestamp9_ntz and '2025-07-01'::timestamp9_ntz;

----------------------------------------------------------------------
-- GROUP 12: CTE
----------------------------------------------------------------------

-- In this case ORCA isn't able to tell that the `a` inside `a+1 < 1` is the
-- same `a` as the `cte.a` that's projected out of the CTE, so no inference
-- happens across the join. The filter stays inside the CTE and we don't
-- propagate anything onto t_int_text.a.
explain (costs off) with cte as (select a from t_int_text where a+1 < 1) select * from cte join t_int_text on cte.a = t_int_text.a;
with cte as (select a from t_int_text where a+1 < 1) select * from cte join t_int_text on cte.a = t_int_text.a;


-- Inference that doesn't actually rely on the expression constraint machiner
-- the CTE projects `a + 1` as a computed column `expr`, so the join on
-- c1.expr = c2.expr plus the filter c1.expr = 10 is similar to base column
-- equivalence. To make that obvious we disable GUC
-- optimizer_expression_constraints for this query.

set optimizer_expression_constraints = off;
explain (costs off) with cte as (select a, a + 1 as expr from t_int_text) select c1.a, c2.a as c2_a from cte c1 join cte c2 on c1.expr = c2.expr where c1.expr = 10;
with cte as (select a, a + 1 as expr from t_int_text) select c1.a, c2.a as c2_a from cte c1 join cte c2 on c1.expr = c2.expr where c1.expr = 10;
set optimizer_expression_constraints = on;

----------------------------------------------------------------------
-- GROUP 13: Correlated subqueries
----------------------------------------------------------------------
-- The correlated equality in the subquery's WHERE clause builds an
-- equivalence class that spans the two query levels, so a constraint
-- on one side can be inferred onto the other.

-- Equivalence: {t1.a+1, t2.a}
-- Constraint: t1.a + 1 = 1  (in outer query)
-- Will infer: t2.a = 1 pushed down into the subquery's scan of t2
explain (costs off) select * from t_int_text t1 where t1.a + 1 = 1 and not exists (
  select 1 from t_int2 t2 where t1.a + 1 = t2.a
);
select * from t_int_text t1 where t1.a + 1 = 1 and not exists (
  select 1 from t_int2 t2 where t1.a + 1 = t2.a
);

-- Equivalence: {t1.a+1, t2.a}
-- Constraint: t2.a = 1  (in subquery)
-- Will infer: t1.a + 1 = 1 pushed up onto t1's scan in the outer query
explain (costs off) select * from t_int_text t1 where exists (
  select 1 from t_int2 t2 where t1.a + 1 = t2.a and t2.a = 1
);
select * from t_int_text t1 where exists (
  select 1 from t_int2 t2 where t1.a + 1 = t2.a and t2.a = 1
);

----------------------------------------------------------------------
-- GROUP 14: Opfamily mismatch
----------------------------------------------------------------------
-- ORCA must check that an "equality" operator actually lives in the right
-- opfamily before treating it as true equivalence:
--
-- We use a custom `|=|` operator that compares int4 by absolute value.
-- It is registered as operator 3 so ORCA recognizes it as EcmptEq. But
-- it is NOT in the integer btree opfamily, so any check that looks for
-- hash/btree opfamily membership of the operands must fail.

create function expr_constraint.abseq4(a int4, b int4) returns bool as $$
  select abs(a) = abs(b);
$$ language sql strict immutable;
create function expr_constraint.abslt4(a int4, b int4) returns bool as $$
  select abs(a) < abs(b);
$$ language sql strict immutable;
create function expr_constraint.absgt4(a int4, b int4) returns bool as $$
  select abs(a) > abs(b);
$$ language sql strict immutable;
create function expr_constraint.abscmp4(a int4, b int4) returns int as $$
  select case when abs(a) < abs(b) then -1
              when abs(a) > abs(b) then 1
              else 0 end;
$$ language sql strict immutable;

create operator expr_constraint.|=| (
  procedure = expr_constraint.abseq4,
  leftarg = int4,
  rightarg = int4,
  commutator = |=|);
create operator expr_constraint.|<| (
  procedure = expr_constraint.abslt4,
  leftarg = int4,
  rightarg = int4);
create operator expr_constraint.|>| (
  procedure = expr_constraint.absgt4,
  leftarg = int4,
  rightarg = int4);

create operator family expr_constraint.abs_int_ops using btree;
create operator class expr_constraint.abs_int4_ops for type int4
  using btree family expr_constraint.abs_int_ops as
  operator 1 expr_constraint.|<|,
  operator 3 expr_constraint.|=|,
  operator 5 expr_constraint.|>|,
  function 1 expr_constraint.abscmp4(int4, int4);

-- Replace column with const
-- This rewrite is purely local: it sees `col = const`
-- and tries to literally substitute `const` for `col` in other predicates
-- on that relation.  It does not consult the constraint framework, so
-- the only guard is the opfamily check on the equality operator.
-- This rewrite only triggers when the Select
-- sits over an NAryJoin/LeftOuterJoin, so we wrap each query in a join.
-- We use an inequality join clause so the the predicate derivation does.
--
-- Baseline: regular `=` -- substitution IS valid. The `t2.b = 1` constraint
-- on t2 lets the rewrite swap `t2.b` with `1` in `t1.a > t2.b`, so the t1
-- filter in the plan should look like `a > 1`.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a > t2.b where t2.b = 1;
select * from t_int_text t1 join t_int2 t2 on t1.a > t2.b where t2.b = 1;

-- Custom `|=|`: substitution is blocked. Once `|=|` is inlined, it becomes
-- `abs(t1.b) = 1`. PexprReplaceColWithConst only substitutes base
-- columns, so it has nothing to plug into the join clause `t1.a > t2.b`.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.a > t2.b where t1.b |=| 1;
select * from t_int_text t1 join t_int2 t2 on t1.a > t2.b where t1.b |=| 1;

-- Inference through equivalence
-- The constraint framework needs both halves to do anything useful:
--   * an equality join condition to build the equivalence class, and
--   * a filter that produces a constraint on one member of the class.

-- The filter `t2.b |=| 1` is internally `abs(t2.b) = 1` (after SQL function
-- inlining of `|=|`), which IS a constraint on the phantom expression
-- abs(t2.b). The constraint framework propagates that constraint along the
-- equivalence class to abs(t1.b), so the t1.b scan picks up
-- `abs(b) = 1` as an inferred filter.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.b = t2.b where t2.b |=| 1;
select * from t_int_text t1 join t_int2 t2 on t1.b = t2.b where t2.b |=| 1;

-- The join uses `|=|`, which is not hash equivalence on the base columns.
-- After `|=|` is inlined the join clause becomes `abs(t1.b) = abs(t2.b)`,
-- so the equivalence class is over the phantoms {abs(t1.b), abs(t2.b)},
-- not over {t1.b, t2.b}. Since no constraint exists on abs(t2.b), the
-- constraint framework has nothing to propagate to t1.
-- The `abs(b) = abs(1)` predicate that does land on t1 comes from
-- column/const rewrite: PexprReplaceColWithConst.
explain (costs off) select * from t_int_text t1 join t_int2 t2 on t1.b |=| t2.b where t2.b = 1;
select * from t_int_text t1 join t_int2 t2 on t1.b |=| t2.b where t2.b = 1;

-- OR-to-IN conversion
-- After `|=|` is inlined, the predicate becomes `abs(b) = 1 OR abs(b) = 2`.
-- The constraint framework builds a constraint on the phantom abs(b), and
-- since OR-to-IN rewriting now supports phantoms, the disjunction is
-- collapsed to `abs(b) = ANY ({1,2}::integer[])`.
set optimizer_array_constraints = on;
explain (costs off) select * from t_int_text where b |=| 1 or b |=| 2;
select * from t_int_text where b |=| 1 or b |=| 2;
reset optimizer_array_constraints;

----------------------------------------------------------------------
-- GROUP 15: UNION ALL
----------------------------------------------------------------------

-- A couple of things worth noting here.
--
-- First, the two union children project different types: the first child
-- projects (numeric, float), while the second projects (int, int). UNION ALL
-- forces schema alignment, so the second child's columns will eventually be
-- cast up to (numeric, float). That cast happens above the projection, which
-- itself sits above the join, so it has no effect on predicate inference
-- within either union child.
--
-- Second, we will see a predicate inferred on t2.b in the first union child
-- but no analogous inference on t4.a in the second child. The
-- reason is t3.c::int (text->int) goes through CScalarCoerceViaIO, which the
-- constraint framework's phantom-colref map isn't able to dedup. This is
-- because CScalarCoerceViaIO::Matches()
-- currently compares the operator's Location() field, which is the
-- byte offset of the cast token in the original SQL text and is meant for
-- error-message highlighting only. As a result, the t3.c::int in the join
-- condition and the t3.c::int in the WHERE clause are seen as distinct
-- expressions, get assigned two different phantom colrefs, and the
-- equivalence class built from the join predicate never bridges to the
-- range constraint built from the BETWEEN. (Within the BETWEEN itself the
-- two coerces share a Location, courtesy of the parser aliasing the left
-- operand of BETWEEN, so the >= / <= dedup correctly to one phantom.)
-- Location should not participate in operator equality, but since we don't
-- intend to expand the scope of the first iteration of expression-
-- constraint support, we are leaving the fix for a follow-up.
explain (costs off)
select t1.a as key, t2.b::float as val
from t_numeric t1 join t_int2 t2 on t1.a = t2.b
where t1.a between 5.5 and 10.5
union all
select t3.c::int, t4.b
from t_int_text t3 join t_int3 t4 on t3.c::int = t4.a
where t3.c::int between 5 and 10;
select t1.a as key, t2.b::float as val
from t_numeric t1 join t_int2 t2 on t1.a = t2.b
where t1.a between 5.5 and 10.5
union all
select t3.c::int, t4.b
from t_int_text t3 join t_int3 t4 on t3.c::int = t4.a
where t3.c::int between 5 and 10;

----------------------------------------------------------------------
-- CLEANUP
----------------------------------------------------------------------

-- start_ignore
drop schema if exists expr_constraint cascade;
-- end_ignore
