@gplogfilter
Feature: gplogfilter tests

  # Read logs from csv and gzip file scenarios
  Scenario: gplogfilter should read csv gzip non-empty file
      Given the user runs "gplogfilter -C 25 'test/behave/mgmt_utils/steps/data/gplogfilter/gpdb-2024-10-03_145458.csv.gz'"
      Then gplogfilter should return a return code of 0
      And gplogfilter should print "select \* from gp_segment_configuration;" to stdout
      And gplogfilter should print "START_REPLICATION 0/C000000 TIMELINE 1" to stdout
      And gplogfilter should print "in:      12 lines,      12 log entries; timestamps from 2024-10-03 14:54:58.036580 to 2024-10-03 15:13:32.029949" on stderr as message
      And gplogfilter should print "match:      12 lines,      12 log entries" on stderr as message
      And gplogfilter should print "out:      12 lines,      12 log entries" on stderr as message

  Scenario: gplogfilter should read csv non-empty file
      When the user runs "gplogfilter -C 25 'test/behave/mgmt_utils/steps/data/gplogfilter/gpdb-2024-10-03_145458.csv'"
      Then gplogfilter should return a return code of 0
      And gplogfilter should print "select \* from gp_segment_configuration;" to stdout
      And gplogfilter should print "START_REPLICATION 0/C000000 TIMELINE 1" to stdout
      And gplogfilter should print "in:      14 lines,      14 log entries; timestamps from 2024-10-03 14:54:58.036580 to 2024-10-03 15:14:58.560978" on stderr as message
      And gplogfilter should print "match:      14 lines,      14 log entries" on stderr as message
      And gplogfilter should print "out:      14 lines,      14 log entries" on stderr as message

  Scenario: gplogfilter should read csv gzip empty file
      When the user runs command "touch /tmp/empty_file.csv.gz"
      When the user runs "gplogfilter -C 25 '/tmp/empty_file.csv.gz'"
      Then gplogfilter should return a return code of 0
      Then the user runs command "rm /tmp/empty_file.csv.gz"

  Scenario: gplogfilter should read csv empty file
      When the user runs command "touch /tmp/empty_file.csv"
      When the user runs "gplogfilter -C 25 '/tmp/empty_file.csv'"
      Then gplogfilter should return a return code of 0
      Then the user runs command "rm /tmp/empty_file.csv"

  Scenario: gplogfilter should throw a valid error while reading non existent file
      When the user runs "gplogfilter -C 2 'test/behave/mgmt_utils/steps/data/gplogfilter/IdonotExists'"
      Then gplogfilter should return a return code of 2
      And gplogfilter should print "\[Errno 2\] No such file or directory" error message

  Scenario: gplogfilter should read csv gzip non-empty file with multiple column options
      Given the user runs "gplogfilter -C 1,2,3 'test/behave/mgmt_utils/steps/data/gplogfilter/gpdb-2024-10-03_145458.csv.gz'"
      Then gplogfilter should return a return code of 0
      And gplogfilter should print "2024-10-03 15:13:32.012714 IST|josunil|postgres" to stdout

  # Time-based filtering scenarios
  Scenario: gplogfilter should skip files based on filename timestamp after end time
      Given the user runs "gplogfilter -b '2025-08-07 10:00:00' -e '2025-08-07 12:00:00' 'test/behave/mgmt_utils/steps/data/gplogfilter/gpdb-2025-08-07_100000.csv' 'test/behave/mgmt_utils/steps/data/gplogfilter/gpdb-2025-08-07_140000.csv'"
      Then gplogfilter should return a return code of 0
      And gplogfilter should print "SKIP file \(started 2025-08-07 14:00:00 after end time 2025-08-07 12:00:00\)\: gpdb-2025-08-07_140000.csv" on stderr as message
      And gplogfilter should print "---------- .*/gpdb-2025-08-07_100000.csv ----------" on stderr as message

  Scenario: gplogfilter should process files within time range
      Given the user runs "gplogfilter -b '2025-08-07 10:00:00' -e '2025-08-07 14:00:00' 'test/behave/mgmt_utils/steps/data/gplogfilter/gpdb-2025-08-07_110000.csv'"
      Then gplogfilter should return a return code of 0
      And gplogfilter should print "---------- .*/gpdb-2025-08-07_110000.csv ----------" on stderr as message
      And gplogfilter should not print "SKIP file" error message

  Scenario: gplogfilter should work without timestamp filtering
      Given the user runs "gplogfilter 'test/behave/mgmt_utils/steps/data/gplogfilter/gpdb-2025-08-07_100000.csv'"
      Then gplogfilter should return a return code of 0
      And gplogfilter should print "---------- .*/gpdb-2025-08-07_100000.csv ----------" on stderr as message
      And gplogfilter should not print "SKIP file" error message
