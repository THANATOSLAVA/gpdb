---
title: pgaudit
---

The PostgreSQL Audit Extension, or `pgaudit`, provides detailed session and object audit logging via the standard logging facility provided by PostgreSQL. The goal of PostgreSQL Audit is to provide the tools needed to produce audit logs required to pass certain government, financial, or ISO certification audits.

## <a id="topic_reg"></a>Installing and Registering the Module

The `pgaudit` module is installed when you install Greenplum Database. To use it, enable the extension as a preloaded library and restart Greenplum Database.

First, check if there are any preloaded shared libraries by running the following command:

```
$ gpconfig -s shared_preload_libraries
```

Use the output of the above command to enable the `pgaudit` module, along any other shared libraries, and restart Greenplum Database:

```
$ gpconfig -c shared_preload_libraries -v '<other_libraries>,pgaudit'
$ gpstop -ar
```

Register the `pgaudit` extension in each database where you want object audit logging support:

```
$ psql -d <database> -c "CREATE EXTENSION pgaudit"
```

## <a id="topic_info"></a>Module Documentation

### <a id="usage_considerations"></a>Usage Considerations

Depending on configuration settings, pgAudit can generate a substantial volume of logging. Carefully determine which activities require audit logging in your environment to prevent excessive log generation.

For example, in an OLAP environment, audit logging inserts into a large fact table may not be advisable. The log file size will likely exceed the actual data size of the inserts significantly, as logs are stored as text. Since logs are typically stored with the operating system, this can lead to rapid disk space exhaustion. When limiting audit logging to specific tables is not feasible, assess the performance impact during testing and allocate sufficient space on the log volume. Similar considerations apply to OLTP environments, where audit logging may noticeably affect latency even with lower insert volumes.

To reduce the volume of audit logs for `SELECT` and `DML` statements, use object audit logging. For more information, see [Object Auditing](#object-audit-logging). This approach enables you to specify which relations should be logged, thereby decreasing overall log volume. Note that newly created relations must be explicitly added to object audit logging. In scenarios where this becomes cumbersome, consider implementing a programmatic solution that excludes specific tables from logging while including all others by default.

### <a id="settings"></a>Settings

Settings may be modified only by a superuser. Allowing normal users to change their settings would defeat the point of an audit log.

Settings can be specified globally (in `postgresql.conf` or using `ALTER SYSTEM ... SET`), at the database level (using `ALTER DATABASE ... SET`), or at the role level (using `ALTER ROLE ... SET`). Note that settings are not inherited through normal role inheritance and `SET ROLE` will not alter a user's pgAudit settings. This is a limitation of the roles system and not inherent to pgAudit.

#### <a id="pgauditlog"></a>pgaudit.log

Specifies the statement classes to be logged by session audit logging. Possible values are:

- **READ**: `SELECT` and `COPY` when the source is a relation or a query.

- **WRITE**: `INSERT`, `UPDATE`, `DELETE`, `TRUNCATE`, and `COPY` when the destination is a relation.

- **FUNCTION**: Function calls and `DO` blocks.

- **ROLE**: Statements related to roles and privileges: `GRANT`, `REVOKE`, `CREATE/ALTER/DROP ROLE`.

- **DDL**: All `DDL` that is not included in the `ROLE` class.

- **MISC**: Miscellaneous commands, e.g. `DISCARD`, `FETCH`, `CHECKPOINT`, `VACUUM`, `SET`.

- **MISC_SET**: Miscellaneous `SET` commands, e.g. `SET ROLE`.

- **ALL**: Include all of the above.

You can specify multiple classes using a comma-separated list. To exclude specific classes, prefix them with a `-` sign. For more information, see [Session Audit Logging](#session-audit-logging).

The default value is `none`.

#### <a id="pgaudit-log-catalog"></a>pgaudit.log_catalog

Specifies whether session logging should be enabled for statements where all relations are in `pg_catalog`. Disabling this setting reduces noise in the log from tools like `psql` and `PgAdmin` that query the catalog heavily.

The default is `on`.

#### <a id="pgaudit-log-client"></a>pgaudit.log_client

Specifies whether audit log messages should be sent to the client process (such as `psql`) in addition to the server log. This setting is typically disabled but can be enabled for debugging purposes or when immediate visibility of audit events is required.

When `pgaudit.log_client` is enabled, the `pgaudit.log_level` setting determines the severity level of messages sent to the client.

The default is `off`.

#### <a id="pgaudit-log-level"></a>pgaudit.log_level

Specifies the log level for audit log entries. See [Message Severity Levels](../config_params/guc-list.html#log_min_messages) for valid levels. Note that `ERROR`, `FATAL`, and `PANIC` are not permitted. This setting is useful for regression testing and may also be helpful for end-user testing or other purposes.

The `pgaudit.log_level` setting only takes effect when `pgaudit.log_client` is enabled (`on`). When `pgaudit.log_client` is disabled, the default log level is used.

The default is `log`.

#### <a id="pgaudit-log-parameter"></a>pgaudit.log_parameter

Specifies whether audit logging should include the parameters that were passed with the statement. When parameters are present, they will be included in `CSV` format after the statement text.

The default is `off`.

#### <a id="pgaudit-log-relation"></a>pgaudit.log_relation

Determines whether session audit logging creates a separate log entry for each relation (`TABLE`, `VIEW`, etc.) referenced in a `SELECT` or `DML` statement. Enabling this setting provides exhaustive logging without requiring object audit logging configuration.

The default is `off`.

#### <a id="pgaudit-log-statement-once"></a>pgaudit.log_statement_once

Specifies whether the statement text and parameters should be included only with the first log entry for a statement/substatement combination, or with every entry. When enabled (`on`), the statement text and parameters are logged only once per statement/substatement combination, reducing log verbosity. When disabled (`off`), they are included with every log entry.

Enabling this setting reduces log volume but may make it harder to correlate individual log entries with their originating statements. However, the statement/substatement pair combined with the process ID can still be used to identify the statement text from an earlier log entry.

The default is `off`.

#### <a id="pgauditrole"></a>pgaudit.role

Specifies the primary role to use for object audit logging. Multiple audit roles can be defined by granting them to the primary role. This allows multiple groups to be in charge of different aspects of audit logging.

There is no default.

### <a id="session-audit-logging"></a>Session Audit Logging

Session audit logging provides detailed logs of all statements executed by a user in the backend.

#### <a id="session-audit-logging-configuration"></a>Configuration

Session logging is enabled with the [pgaudit.log](#pgauditlog) setting.

Enable session logging for all `DML`, `DDL`, and log all relations in `DML` statements:

```
set pgaudit.log = 'write, ddl';
set pgaudit.log_relation = on;
```
Enable session logging for all commands except `MISC` and raise audit log messages as `NOTICE`:

```
set pgaudit.log = 'all, -misc';
set pgaudit.log_level = notice;
```

#### <a id="session-audit-logging-example"></a>Example

In this example, session audit logging is used to log `DDL` and `SELECT` statements. Note that the `INSERT` statement is not logged because the `WRITE` class is not enabled.

_SQL_:

```
set pgaudit.log = 'read, ddl';

create table account
(
    id int,
    name text,
    password text,
    description text
);

insert into account (id, name, password, description)
             values (1, 'user1', 'HASH1', 'blah, blah');

select *
    from account;
```

_Log Output_:

```
AUDIT: SESSION,1,1,DDL,CREATE TABLE,TABLE,public.account,create table account
(
    id int,
    name text,
    password text,
    description text
);,<not logged>
AUDIT: SESSION,2,1,READ,SELECT,,,select *
    from account,,<not logged>
```

### <a id="object-audit-logging"></a>Object Audit Logging

Object audit logging captures statements that affect specific database relations. It supports `SELECT`, `INSERT`, `UPDATE`, and `DELETE` commands. Note that `TRUNCATE` operations are not included in object audit logging.

This feature provides more granular control than `pgaudit.log = 'read, write'`, allowing you to audit specific tables or views rather than all read and write operations. While using both session and object logging together may seem redundant, they can complement each other—for example, you might use session logging to capture all statements broadly, then add object logging to obtain detailed audit information for specific critical relations.

#### <a id="object-audit-logging-configuration"></a>Configuration

Object-level audit logging is implemented through the roles system. The [pgaudit.role](#pgauditrole) setting specifies the role used for audit logging. A relation (`TABLE`, `VIEW`, etc.) will be audit logged when the audit role has permissions for the command being executed or inherits those permissions from another role. This mechanism allows you to effectively configure multiple audit roles even though only a single master role exists in any given context.

To enable object audit logging, set [pgaudit.role](#pgauditrole) to `auditor` and grant `SELECT` and `DELETE` privileges on the `account` table. Once configured, any `SELECT` or `DELETE` statements executed on the `account` table will be logged:

```
set pgaudit.role = 'auditor';

grant select, delete
   on public.account
   to auditor;
```

#### <a id="object-audit-logging-example"></a>Example

This example demonstrates object audit logging with a granular approach to logging `SELECT` and `DML` statements. The `account` table uses column-level permissions to control logging, while the `account_role_map` table uses table-level permissions.

_SQL_:

```
set pgaudit.role = 'auditor';

create table account
(
    id int,
    name text,
    password text,
    description text
);

grant select (password)
   on public.account
   to auditor;

select id, name
  from account;

select password
  from account;

grant update (name, password)
   on public.account
   to auditor;

update account
   set description = 'yada, yada';

update account
   set password = 'HASH2';

create table account_role_map
(
    account_id int,
    role_id int
);

grant select
   on public.account_role_map
   to auditor;

select account.password,
       account_role_map.role_id
  from account
       inner join account_role_map
            on account.id = account_role_map.account_id
```

_Log Output_:

```
AUDIT: OBJECT,1,1,READ,SELECT,TABLE,public.account,select password
  from account,<not logged>
AUDIT: OBJECT,2,1,WRITE,UPDATE,TABLE,public.account,update account
   set password = 'HASH2',<not logged>
AUDIT: OBJECT,3,1,READ,SELECT,TABLE,public.account,select account.password,
       account_role_map.role_id
  from account
       inner join account_role_map
            on account.id = account_role_map.account_id,<not logged>
AUDIT: OBJECT,3,1,READ,SELECT,TABLE,public.account_role_map,select account.password,
       account_role_map.role_id
  from account
       inner join account_role_map
            on account.id = account_role_map.account_id,<not logged>
```

### <a id="format"></a>Format

Audit entries are written to the standard logging facility and contain the following columns in comma-separated format. The output is compliant with CSV format only if the log line prefix portion of each log entry is removed.

- **AUDIT_TYPE** - `SESSION` or `OBJECT`.

- **STATEMENT_ID** - Unique statement ID for this session. Each statement ID represents a backend call. Statement IDs are sequential even if some statements are not logged. There may be multiple entries for a statement ID when more than one relation is logged.

- **SUBSTATEMENT_ID** - Sequential ID for each sub-statement within the main statement. For example, calling a function from a query. Sub-statement IDs are continuous even if some sub-statements are not logged. There may be multiple entries for a sub-statement ID when more than one relation is logged.

- **CLASS** - e.g. `READ`, `ROLE` (see [pgaudit.log](#pgauditlog)).

- **COMMAND** - e.g. `ALTER TABLE`, `SELECT`.

- **OBJECT_TYPE** - `TABLE`, `INDEX`, `VIEW`, etc. Available for `SELECT`, `DML` and most `DDL` statements.

- **OBJECT_NAME** - The fully-qualified object name (e.g. public.account). Available for `SELECT`, `DML` and most `DDL` statements.

- **STATEMENT** - Statement executed on the backend.

- **PARAMETER** - If `pgaudit.log_parameter` is set then this field will contain the statement parameters as quoted CSV or `<none>` if there are no parameters. Otherwise, the field is `<not logged>`.

To configure log output, use the [Error Reporting and Logging Parameters](../config_params/guc_category-list.html#topic29). The Greenplum Database log format includes timestamp, user name, database name, process ID, and other fields. For the complete log event format, refer to [Monitoring Greenplum Database Log Files](../../best_practices/logfiles.html).

### <a id="caveats"></a>Limitations and Special Cases

When objects are renamed, the audit log records the new name rather than the original name. For example, renaming a table produces the following audit entry:

```
ALTER TABLE test RENAME TO test2;

AUDIT: SESSION,36,1,DDL,ALTER TABLE,TABLE,public.test2,ALTER TABLE test RENAME TO test2,<not logged>
```

A command may be logged multiple times. For example, when creating a table with a primary key, the index for the primary key is logged independently, resulting in separate audit entries for both the table and the index. However, all entries share the same statement ID.

Autovacuum and Autoanalyze operations are not logged.

Statements executed after a transaction enters an aborted state are not audit logged. The statement that caused the error and any subsequent statements in the aborted transaction are logged as ERRORs by the standard logging facility.
