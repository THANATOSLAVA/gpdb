-- Create custom fomatter in function
CREATE OR REPLACE FUNCTION customfmt_in() RETURNS record
AS '$libdir/customfmt_example.so', 'customfmt_import'
LANGUAGE C STABLE;
