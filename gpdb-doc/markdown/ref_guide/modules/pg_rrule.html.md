# pg\_rrule 

The `pg_rrule` module provides the RRULE data type for Greenplum Database.

The Greenplum Database `pg_rrule` module is based on the PostgreSQL [pg_rrule](https://github.com/petropavel13/pg_rrule) extension version 0.2.0.

## <a id="pg-rrule-install"></a>Installing and Registering the Module

The `pg\_rrule` module is installed when you install Greenplum Database. Before you can use the data type defined in the module, you must register the `pg\_rrule` extension in each database in which you want to use the type:

```
CREATE EXTENSION pg_rrule;
```

Refer to [Installing Additional Supplied Modules](https://techdocs.broadcom.com/us/en/vmware-tanzu/data-solutions/tanzu-greenplum/7/greenplum-database/install_guide-install_modules.html) for more information.

## Using the pg\_rrule Module

The `pg_rrule` extension provides support for the `rrule` data type. You can cast an RFC 2445 string to the `rrule` type.

```
SELECT 'FREQ=WEEKLY;INTERVAL=1;WKST=MO;UNTIL=20200101T045102Z'::rrule;
+------------------------------------+
| rrule                              |
|------------------------------------|
| FREQ=WEEKLY;UNTIL=20200101T045102Z |
+------------------------------------+
SELECT 1
Time: 0.004s
```


You can extract fields from an `rrule` value using the following functions:

```
get_freq
get_until
get_untiltz
get_count
get_interval
get_bysecond
get_byminute
get_byhour
get_byday
get_bymonthday
get_byyearday
get_byweekno
get_bymonth
get_bysetpos
get_wkst
```


### <a id="example_pg-rrule"></a>Example

```
SELECT get_freq('FREQ=WEEKLY;INTERVAL=1;WKST=MO;UNTIL=20200101T045102Z'::rrule);
+----------+
| get_freq |
|----------|
| WEEKLY   |
+----------+
SELECT 1
Time: 0.006s
```


If the `rrule` data contains a `FREQ` field, you can expand it to generate timestamp occurrences:

```
SELECT * FROM
      unnest(     get_occurrences('FREQ=WEEKLY;INTERVAL=1;WKST=MO;UNTIL=20200101T045102Z;BYDAY=SA;BYHOUR=10;BYMINUTE=51;BYSECOND=2'::rrule,
              '2019-12-07 10:51:02'::timestamp)
      );

+---------------------+
| unnest              |
|---------------------|
| 2019-12-07 10:51:02 |
| 2019-12-14 10:51:02 |
| 2019-12-21 10:51:02 |
| 2019-12-28 10:51:02 |
+---------------------+
```

## <a id="limitations"></a>Limitations

The `pg_rrule` module has the following limitations:

- The `rrule` data type does not support hash and comparison operators.
- You cannot use the `rrule` type as a partition key or create an index on it.
- RSCALE (RFC7529) is not supported.
- Evaluate `libical` compatibility before upgrading the operating system version.


## <a id="topic_info"></a>Module Documentation

See [pg\_rrule](https://github.com/petropavel13/pg_rrule) in the PostgreSQL documentation for detailed information about the individual functions in this module.

