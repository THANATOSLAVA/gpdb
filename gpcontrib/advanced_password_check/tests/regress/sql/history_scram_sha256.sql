----------------------------------------------------------------------
-- SCRAM-SHA-256
SET password_hash_algorithm TO 'SCRAM-SHA-256';

-- Because of the mechanism of 'SCRAM-SHA-256', password history will not work
-- Same password for the same user will generate different 'SCRAM-SHA-256' strings

-- All of the following operations will succeed

\i ./sql/history.sql
