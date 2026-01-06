pg_rrule
========

Synopsis
--------

  RRULE field type for PostgreSQL

Usage
-----

 SELECT 'FREQ=WEEKLY;INTERVAL=1;WKST=MO;UNTIL=20200101T045102Z;BYDAY=SA;BYHOUR=10;BYMINUTE=51;BYSECOND=2'::rrule;
                                    rrule
 ------------------------------------------------------------------------------
  FREQ=WEEKLY;UNTIL=20200101T045102Z;BYSECOND=2;BYMINUTE=51;BYHOUR=10;BYDAY=SA
 (1 row)

 SELECT * FROM
     unnest(
         rrule_get_occurrences('FREQ=WEEKLY;INTERVAL=1;WKST=MO;UNTIL=20200101T045102Z;BYDAY=SA;BYHOUR=10;BYMINUTE=51;BYSECOND=2'::rrule,
             '2019-12-07 10:51:02+00'::timestamp with time zone)
     );
          unnest
 ------------------------
  2019-12-07 10:51:02+00
  2019-12-14 10:51:02+00
  2019-12-21 10:51:02+00
  2019-12-28 10:51:02+00
 (4 rows)

 SELECT * FROM
     unnest(
         rrule_get_occurrences('FREQ=WEEKLY;INTERVAL=1;WKST=MO;UNTIL=20200101T045102Z;BYDAY=SA;BYHOUR=10;BYMINUTE=51;BYSECOND=2'::rrule,
             '2019-12-07 10:51:02'::timestamp)
     );
        unnest
 ---------------------
  2019-12-07 10:51:02
  2019-12-14 10:51:02
  2019-12-21 10:51:02
  2019-12-28 10:51:02
 (4 rows)


Notes
-----

The rrule data type does not have hash and compare function. rrule type can not be used in ORDER BY or DISTRIBUTED BY.

The binary structure for rrule types depends on the libical.so library on each machine.
Ensure that all machines use the same version of libical.so.
If need to upgrade libical, use pg_dump for migration instead of copying files directly (the process is similar to upgrading libc).


Author
------

petropavel (https://github.com/petropavel13)
modified by Greenplum team.

Copyright and License
---------------------

MIT License (MIT)

Copyright (c) 2014 petropavel.
Copyright (C) 2024 VMware by Broadcom.
