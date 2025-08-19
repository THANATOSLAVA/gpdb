import os
import sys
import unittest
import tempfile
import subprocess
import time
import gzip
import imp

from mock import *
from .gp_unittest import *

from datetime import datetime, timedelta
from StringIO import StringIO
from io import BytesIO


class TestGplogfilter(GpTestCase):
    """Test cases for gplogfilter functionality"""

    def setUp(self):
        """Set up test environment"""
        # because gplogfilter does not have a .py extension,
        # we have to use imp to import it
        # if we had a gplogfilter.py, this is equivalent to:
        #   import gplogfilter
        #   self.subject = gplogfilter
        gplogfilter_file = os.path.abspath(os.path.dirname(__file__) + "/../../../gplogfilter")
        self.test_dir = tempfile.mkdtemp()
        self.gplogfilter_path = gplogfilter_file

        # Create mock options for unit tests
        self.mock_options = Mock()
        self.mock_options.verbose = True

        # Store original sys.argv to avoid affecting main execution
        self.old_sys_argv = sys.argv
        sys.argv = []  # We need to do this otherwise, the parser will read the command line as the default arguments.

        try:
            # Temporarily provide a dummy input file to prevent IOError
            sys.argv = ['gplogfilter', '/dev/null']

            # Use the same approach as test_unit_gpexpand.py
            # The key is that we'll catch any SystemExit but the functions will be loaded
            # Capture stdout/stderr to suppress log output during import
            try:
                with patch('sys.stdout', new_callable=StringIO), \
                     patch('sys.stderr', new_callable=StringIO):
                    self.subject = imp.load_source('gplogfilter', gplogfilter_file)
            except (SystemExit, IOError):
                # Even if the main execution fails, the functions should be defined
                # Try to get a reference to the module that was partially loaded
                if 'gplogfilter' in sys.modules:
                    self.subject = sys.modules['gplogfilter']
                else:
                    # Last resort: re-import with more patches and suppress output
                    with patch('gppylib.commands.gp.get_coordinatordatadir', return_value=None), \
                         patch('sys.exit'), \
                         patch('sys.stdout', new_callable=StringIO), \
                         patch('sys.stderr', new_callable=StringIO):
                        self.subject = imp.load_source('gplogfilter', gplogfilter_file)
        finally:
            # Restore original sys.argv
            sys.argv = self.old_sys_argv

    def tearDown(self):
        """Clean up test files"""
        import shutil
        shutil.rmtree(self.test_dir, ignore_errors=True)
        sys.argv = self.old_sys_argv
        super(TestGplogfilter, self).tearDown()

    def create_csv_file(self, filename, file_timestamp=None, modify_time=None):
        """Create a test CSV file with optional timestamp manipulation"""
        filepath = os.path.join(self.test_dir, filename)

        # Create minimal valid CSV content
        with open(filepath, 'w') as f:
            if file_timestamp:
                timestamp_str = file_timestamp.strftime('%Y-%m-%d %H:%M:%S.%f')
            else:
                timestamp_str = '2024-01-01 10:00:00.000000'

            # Create a valid GPDB CSV log entry
            f.write('"{0}","user","db","pid","thread","host","port","session_time","transaction_id","gp_session_id","gp_command_count","gp_segment","slice_id","distr_tranx_id","local_tranx_id","sub_tranx_id","ERROR","message"\n'.format(timestamp_str))

        # Set file modification time if specified
        if modify_time:
            import time as time_module
            mtime = time_module.mktime(modify_time.timetuple()) + modify_time.microsecond / 1e6
            os.utime(filepath, (mtime, mtime))

        return filepath

    def create_test_log_file(self, filename, content_lines):
        """Create a test log file with specified content"""
        filepath = os.path.join(self.test_dir, filename)
        with open(filepath, 'w') as f:
            for line in content_lines:
                f.write(line + '\n')
        return filepath

    def create_test_file(self, filename, modify_time=None):
        """Create a test file with optional modification time"""
        filepath = os.path.join(self.test_dir, filename)
        with open(filepath, 'w') as f:
            f.write('test content')

        if modify_time:
            import time as time_module
            mtime = time_module.mktime(modify_time.timetuple()) + modify_time.microsecond / 1e6
            os.utime(filepath, (mtime, mtime))

        return filepath

    def run_gplogfilter(self, args, files):
        """Run gplogfilter with given arguments and files"""
        cmd = [sys.executable, self.gplogfilter_path] + args + files
        result = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        stdout, stderr = result.communicate()
        result.stdout = stdout
        result.stderr = stderr
        return result

    # Integration tests (end-to-end functionality)
    def test_skip_files_after_end_time(self):
        """Test that files starting after end time are skipped"""
        # Create test files
        file1 = self.create_csv_file('gpdb-2024-01-01_100000.csv')  # 10:00:00
        file2 = self.create_csv_file('gpdb-2024-01-01_140000.csv')  # 14:00:00

        # Search for logs between 10:00 and 12:00
        result = self.run_gplogfilter(
            ['-b', '2024-01-01 10:00:00', '-e', '2024-01-01 12:00:00'],
            [file1, file2]
        )

        self.assertEqual(result.returncode, 0)
        self.assertIn('SKIP file (started 2024-01-01 14:00:00 after end time', result.stderr)
        self.assertIn('----------  ' + file1 + ' ---------- ', result.stderr)

    def test_process_files_within_range(self):
        """Test that files within the time range are processed"""
        file1 = self.create_csv_file('gpdb-2024-01-01_110000.csv')

        # File should be processed (starts at 11:00, range is 10:00-14:00)
        result = self.run_gplogfilter(
            ['-b', '2024-01-01 10:00:00', '-e', '2024-01-01 14:00:00'],
            [file1]
        )

        self.assertEqual(result.returncode, 0)
        self.assertIn('----------  ' + file1 + ' ---------- ', result.stderr)
        self.assertNotIn('SKIP file', result.stderr)

    def test_no_regression_without_timestamps(self):
        """Test that normal operation (without timestamp filtering) still works"""
        file1 = self.create_csv_file('gpdb-2024-01-01_100000.csv')

        # Run without timestamp filtering
        result = self.run_gplogfilter([], [file1])

        self.assertEqual(result.returncode, 0)
        self.assertIn('----------  ' + file1 + ' ---------- ', result.stderr)
        self.assertNotIn('SKIP file', result.stderr)

    def test_non_csv_files_not_affected(self):
        """Test that non-CSV files are not affected by timestamp filtering"""
        # Create a non-CSV file
        non_csv_file = os.path.join(self.test_dir, 'startup.log')
        with open(non_csv_file, 'w') as f:
            f.write('2024-01-01 10:00:00: INFO: Test log message\n')

        result = self.run_gplogfilter(
            ['-b', '2024-01-01 10:00:00', '-e', '2024-01-01 14:00:00'],
            [non_csv_file]
        )

        self.assertEqual(result.returncode, 0)
        self.assertIn('----------  ' + non_csv_file + ' ---------- ', result.stderr)
        # Non-CSV files should not be skipped based on filename timestamp
        self.assertNotIn('SKIP file.*startup.log', result.stderr)

    # Unit tests for extracted functions
    def test_skip_csv_file_by_filename_skip_after_end(self):
        """Test skip_csv_file_by_filename returns True when file is after end time"""
        end_time = datetime(2024, 1, 1, 12, 0, 0)
        filename = "gpdb-2024-01-01_140000.csv"  # 14:00:00 > 12:00:00

        with patch('sys.stderr', new_callable=StringIO) as mock_stderr:
            result = self.subject.skip_csv_file_by_filename(
                filename, end_time, self.mock_options
            )

        self.assertTrue(result)
        stderr_output = mock_stderr.getvalue()
        self.assertIn("SKIP file (started 2024-01-01 14:00:00 after end time", stderr_output)

    def test_skip_csv_file_by_filename_no_skip_before_end(self):
        """Test skip_csv_file_by_filename returns False when file is before end time"""
        end_time = datetime(2024, 1, 1, 14, 0, 0)
        filename = "gpdb-2024-01-01_120000.csv"  # 12:00:00 < 14:00:00

        result = self.subject.skip_csv_file_by_filename(
            filename, end_time, self.mock_options
        )

        self.assertFalse(result)

    def test_skip_csv_file_by_filename_no_skip_non_gpdb(self):
        """Test skip_csv_file_by_filename returns False for non-gpdb files"""
        end_time = datetime(2024, 1, 1, 12, 0, 0)
        filename = "postgres-2024-01-01_140000.csv"

        result = self.subject.skip_csv_file_by_filename(
            filename, end_time, self.mock_options
        )

        self.assertFalse(result)

    def test_skip_file_by_mtime_skip_when_conditions_met(self):
        """Test skip_file_by_mtime returns True when all skip conditions are met"""
        begin_time = datetime(2024, 1, 1, 12, 0, 0)
        file_mtime = datetime(2024, 1, 1, 10, 0, 0)
        test_file = self.create_test_file('test.log', file_mtime)

        with patch('sys.stderr', new_callable=StringIO) as mock_stderr:
            should_skip = self.subject.skip_file_by_mtime(
                test_file, 'test.log', begin_time, True, self.mock_options  # files_auto_discovered=True
            )

        self.assertTrue(should_skip)
        stderr_output = mock_stderr.getvalue()
        self.assertIn("SKIP file (last modified time", stderr_output)
        self.assertIn("test.log", stderr_output)

    def test_skip_file_by_mtime_no_skip_when_not_auto_discovered(self):
        """Test skip_file_by_mtime returns False when files are not auto-discovered"""
        begin_time = datetime(2024, 1, 1, 12, 0, 0)
        file_mtime = datetime(2024, 1, 1, 10, 0, 0)
        test_file = self.create_test_file('test.log', file_mtime)

        should_skip = self.subject.skip_file_by_mtime(
            test_file, 'test.log', begin_time, False, self.mock_options  # files_auto_discovered=False
        )

        self.assertFalse(should_skip)

    def test_skip_file_by_mtime_no_skip_when_begin_is_none(self):
        """Test skip_file_by_mtime returns False when begin time is None"""
        file_mtime = datetime(2024, 1, 1, 10, 0, 0)
        test_file = self.create_test_file('test.log', file_mtime)

        should_skip = self.subject.skip_file_by_mtime(
            test_file, 'test.log', None, True, self.mock_options
        )

        self.assertFalse(should_skip)

    def test_skip_file_by_mtime_handles_file_errors_gracefully(self):
        """Test skip_file_by_mtime handles file access errors gracefully"""
        begin_time = datetime(2024, 1, 1, 12, 0, 0)
        nonexistent_file = os.path.join(self.test_dir, 'nonexistent.log')

        with patch('sys.stderr', new_callable=StringIO) as mock_stderr:
            should_skip = self.subject.skip_file_by_mtime(
                nonexistent_file, 'nonexistent.log', begin_time, True, self.mock_options
            )

        self.assertFalse(should_skip)  # Conservative approach: process the file
        stderr_output = mock_stderr.getvalue()
        self.assertIn("Could not get file modification time", stderr_output)

if __name__ == '__main__':
    run_tests()
