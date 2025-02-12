@gplogfilter
Feature: gplogfilter tests able to read csv and gzip files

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
