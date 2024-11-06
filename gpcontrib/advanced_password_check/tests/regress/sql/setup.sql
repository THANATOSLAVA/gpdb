-- NOTE: these UDFs are only used for test
CREATE FUNCTION advanced_password_check.change_expiration_for_user(text, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.change_user_pass_history(text, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE FUNCTION advanced_password_check.change_block_until_for_user(text, text, integer, integer)
  RETURNS void strict AS '$libdir/advanced_password_check.so' LANGUAGE C;

CREATE OR replace FUNCTION create_valid_until(name TEXT, n INTEGER)
  RETURNS void
  LANGUAGE plpgsql
AS
$$
  DECLARE
	ts TIMESTAMP := now() + format('%s days', n)::interval;
  BEGIN
	EXECUTE format('CREATE ROLE %I WITH login password ''a'' valid until %L', name, ts);
  END;
$$;

CREATE OR replace FUNCTION alter_valid_until(name TEXT, n INTEGER, pass TEXT)
  RETURNS void
  LANGUAGE plpgsql
AS
$$
  DECLARE
	stmt TEXT;
	ts TIMESTAMP := now() + format('%s days', n)::INTERVAL;
  BEGIN
	IF LENGTH(pass) > 0 THEN
	  stmt := format('ALTER ROLE %I WITH PASSWORD %L VALID UNTIL %L', name, pass, ts);
	ELSE
	  stmt := format('ALTER ROLE %I WITH VALID UNTIL %L', name, ts);
	END IF;
	EXECUTE stmt;
  END;
$$;
