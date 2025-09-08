#!/usr/bin/env python3
#
# Copyright (c) Greenplum Inc 2008. All Rights Reserved.
#
# Unit Testing of catalog module.
#

from mock import call, Mock, patch, ANY, MagicMock
from gppylib.test.unit.gp_unittest import GpTestCase, FakeCursor
from gppylib.util.gp_utils import get_startup_recovery_remaining_bytes
from gppylib.util.gp_utils import split_walfile_name
from gppylib.util.gp_utils import Banner


class GpUtilsTestCase(GpTestCase):
    def setUp(self):
        mock_logger = Mock(spec=['log', 'warn', 'info', 'debug', 'error', 'warning', 'fatal'])
        self.apply_patches([
            patch('gppylib.commands.gp.Command.__init__', return_value=None),
            patch('gppylib.commands.gp.Command.run', return_value=None),
            patch('gppylib.commands.gp.Command.get_return_code', return_value=0),
            patch('gppylib.commands.gp.Command.get_stdout', side_effect=["postgres: 7002, startup process   recovering  000000030000052D0000000C", "0000000100000BAD00000025"]),
            patch('gppylib.db.dbconn.DbURL'),
            patch('gppylib.db.dbconn.connect'),
            patch('gppylib.db.dbconn.execSQLForSingleton'),
            patch('gppylib.util.gp_utils.logger', return_value=mock_logger)
        ])

        self.mock_logger = self.get_mock_from_apply_patch('logger')

    @patch('gppylib.commands.gp.Command.get_return_code', return_value=1)
    def test_get_startup_recovery_remaining_bytes_command_fails(self, mock):
        self.assertEqual(get_startup_recovery_remaining_bytes("sdw1", 7002, "/data/demo/1"), None)
        self.assertEqual([call("No postgres process running on host sdw1 and port 7002")], self.mock_logger.debug.call_args_list)

    @patch('gppylib.commands.gp.Command.get_stdout', return_value="")
    def test_get_startup_recovery_remaining_bytes_returns_None(self, mock):
        self.assertEqual(get_startup_recovery_remaining_bytes("sdw1", 7002, "/data/demo/1"), None)
        self.assertEqual([call("No startup recovery process running on host sdw1 and port 7002")], self.mock_logger.debug.call_args_list)

    @patch('gppylib.db.dbconn.connect', side_effect=Exception('Error'))
    def test_get_startup_recovery_remaining_bytes_db_connect_raises_exception(self, mock):
        get_startup_recovery_remaining_bytes("sdw1", 7002, "/data/demo/1")
        self.assertEqual([call("Failed to get wal_segment_size, err: Error")], self.mock_logger.debug.call_args_list)

    @patch('gppylib.db.dbconn.execSQLForSingleton', side_effect=Exception('Error'))
    def test_get_startup_recovery_remaining_bytes_db_query_raises_exception(self, mock):
        get_startup_recovery_remaining_bytes("sdw1", 7002, "/data/demo/1")
        self.assertEqual([call("Failed to get wal_segment_size, err: Error")], self.mock_logger.debug.call_args_list)

    @patch('gppylib.util.gp_utils.split_walfile_name', side_effect=Exception('Error'))
    def test_get_startup_recovery_remaining_bytes_splitwalfilename_fails(self, mock):
        get_startup_recovery_remaining_bytes("sdw1", 7002, "/data/demo/1")
        self.assertEqual([call("Failed to split walfile_name, err: Error")],
                         self.mock_logger.debug.call_args_list)

    @patch('gppylib.commands.gp.Command.get_return_code', side_effect=[0, 1])
    def test_get_startup_recovery_pg_waldump_fails(self, mock):
        self.assertEqual(get_startup_recovery_remaining_bytes("sdw1", 7002, "/data/demo/1"), None)
        self.assertEqual([call("Could not fetch last valid walfile name")], self.mock_logger.debug.call_args_list)

    @patch('gppylib.db.dbconn.execSQLForSingleton', side_effect=[67108864])
    def test_get_startup_recovery_remaining_bytes_succeeds(self, mock):
        self.assertEqual(get_startup_recovery_remaining_bytes("sdw1", 7002, "/data/demo/1"), 7148503302144)

    def test_split_walfile_name_raises_exception(self):
        with self.assertRaises(Exception) as ex:
            split_walfile_name("000000030000052D000000.C", 67108864)
        self.assertTrue('Invalid WAL file name "000000030000052D000000.C"' in str(ex.exception))

    def test_split_walfile_name_succeeds(self):
        tli, segno = split_walfile_name("000000030000052D0000000C", 67108864)
        self.assertEqual(tli, 3)
        self.assertEqual(segno, 84812)

class BannerTestCase(GpTestCase):
    def setUp(self):
        # Clear any existing cache before each test
        mock_logger = Mock(spec=['log', 'warn', 'info', 'debug', 'error', 'warning', 'fatal'])
        self.apply_patches([
            patch('gppylib.util.gp_utils.Command'),
            patch('gppylib.util.gp_utils.gplog.get_default_logger', return_value=mock_logger),
            patch('gppylib.util.gp_utils.logger', return_value=mock_logger)
        ])

        self.mock_command = self.get_mock_from_apply_patch('Command')
        self.mock_logger = self.get_mock_from_apply_patch('logger')

    def test_remove_banner_empty_input(self):
        """Test remove_banner with empty input string."""
        result = Banner.remove_banner("testhost", "")
        self.assertEqual(result, "")

        result = Banner.remove_banner("testhost", None)
        self.assertEqual(result, None)

    def test_remove_banner_std_out_empty_input(self):
        """Test remove_banner_std_out with empty input string."""
        result = Banner.remove_banner_std_out("testhost", "")
        self.assertEqual(result, "")

        result = Banner.remove_banner_std_out("testhost", None)
        self.assertEqual(result, None)

    def test_remove_banner_std_err_empty_input(self):
        """Test remove_banner_std_err with empty input string."""
        result = Banner.remove_banner_std_err("testhost", "")
        self.assertEqual(result, "")

        result = Banner.remove_banner_std_err("testhost", None)
        self.assertEqual(result, None)

    def test_remove_banner_with_cached_banners(self):
        """Test remove_banner with pre-cached banners."""
        # Set up cached banners
        Banner.set_banner_for_host("testhost", "STDOUT_BANNER", "STDERR_BANNER")

        input_string = "STDOUT_BANNERHello WorldSTDERR_BANNER"
        result = Banner.remove_banner("testhost", input_string)
        self.assertEqual(result, "Hello World")

    def test_remove_banner_std_out_with_cached_banner(self):
        """Test remove_banner_std_out with pre-cached stdout banner."""
        Banner._stdout_cache.clear()
        # Set up cached stdout banner
        Banner.set_banner_for_host("testhost", stdout_banner="STDOUT_BANNER", stderr_banner="STDERR_BANNER")
        input_string = "STDOUT_BANNERHello World"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Hello World")

    def test_remove_banner_std_err_with_cached_banner(self):
        """Test remove_banner_std_err with pre-cached stderr banner."""
        # Set up cached stderr banner
        Banner.set_banner_for_host("testhost", stdout_banner="STDOUT_BANNER", stderr_banner="STDERR_BANNER")

        input_string = "STDERR_BANNERHello World"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Hello World")

    def test_remove_banner_no_banner_to_remove(self):
        """Test remove_banner when no banner is present."""
        input_string = "Hello World"
        result = Banner.remove_banner("testhost", input_string)
        self.assertEqual(result, "Hello World")

    def test_remove_banner_std_out_no_banner_to_remove(self):
        """Test remove_banner_std_out when no stdout banner is present."""
        input_string = "Hello World"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Hello World")

    def test_remove_banner_std_err_no_banner_to_remove(self):
        """Test remove_banner_std_err when no stderr banner is present."""
        input_string = "Hello World"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Hello World")

    def test_remove_banner_with_detection(self):
        """Test remove_banner with banner detection."""
        # Mock command behavior
        mock_cmd = Mock()
        mock_cmd.was_successful.return_value = True
        mock_cmd.get_stdout.return_value = "STDOUT_BANNER"
        mock_cmd.get_stderr.return_value = "STDERR_BANNER"
        self.mock_command.return_value = mock_cmd

        input_string = "STDOUT_BANNERHello WorldSTDERR_BANNER"
        result = Banner.remove_banner("testhost", input_string)
        self.assertEqual(result, "Hello World")

    def test_remove_banner_std_out_with_detection(self):
        """Test remove_banner_std_out with banner detection."""

        # Mock command behavior
        mock_cmd = Mock()
        mock_cmd.was_successful.return_value = True
        mock_cmd.get_stdout.return_value = "STDOUT_BANNER"
        mock_cmd.get_stderr.return_value = "STDERR_BANNER"
        self.mock_command.return_value = mock_cmd
        input_string = "STDOUT_BANNERHello World"
        result = Banner.remove_banner_std_out("testhost", input_string)

        self.assertEqual(result, "Hello World")

    def test_remove_banner_std_err_with_detection(self):
        """Test remove_banner_std_err with banner detection."""
        # Mock command behavior
        mock_cmd = Mock()
        mock_cmd.was_successful.return_value = True
        mock_cmd.get_stdout.return_value = "STDOUT_BANNER"
        mock_cmd.get_stderr.return_value = "STDERR_BANNER"
        self.mock_command.return_value = mock_cmd

        input_string = "STDERR_BANNERHello World"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Hello World")

    @patch('gppylib.commands.base.Command')
    def test_remove_banner_command_fails(self, mock_command_class):
        """Test remove_banner when command fails."""
        # Mock command behavior
        mock_cmd = Mock()
        mock_cmd.was_successful.return_value = False
        mock_command_class.return_value = mock_cmd

        input_string = "Hello World"
        result = Banner.remove_banner("testhost", input_string)
        self.assertEqual(result, "Hello World")

    def test_remove_banner_command_exception(self):
        """Test remove_banner when command raises exception."""
        # Clear cache to force banner detection
        Banner._stdout_cache.clear()
        Banner._stderr_cache.clear()

        # Mock command to raise exception when instantiated
        self.mock_command.side_effect = Exception("Command failed")

        input_string = "Hello World"
        result = Banner.remove_banner("testhost", input_string)
        self.assertEqual(result, "Hello World")

        # Verify warning was logged
        self.mock_logger.warning.assert_called_once()

    def test_get_cached_banner(self):
        """Test get_cached_banner method."""
        # Initially no cached banners
        stdout_banner, stderr_banner = Banner.get_cached_banner("testhost")
        self.assertIsNone(stdout_banner)
        self.assertIsNone(stderr_banner)

        # Set banners and check
        Banner.set_banner_for_host("testhost", "STDOUT_BANNER", "STDERR_BANNER")
        stdout_banner, stderr_banner = Banner.get_cached_banner("testhost")
        self.assertEqual(stdout_banner, "STDOUT_BANNER")
        self.assertEqual(stderr_banner, "STDERR_BANNER")

    def test_set_banner_for_host(self):
        """Test set_banner_for_host method."""
        # Set both banners
        Banner.set_banner_for_host("testhost", "STDOUT_BANNER", "STDERR_BANNER")
        stdout_banner, stderr_banner = Banner.get_cached_banner("testhost")
        self.assertEqual(stdout_banner, "STDOUT_BANNER")
        self.assertEqual(stderr_banner, "STDERR_BANNER")

    def test_get_cache_info(self):
        """Test get_cache_info method."""
        # Set some banners
        Banner.set_banner_for_host("host1", "STDOUT1", "STDERR1")
        Banner.set_banner_for_host("host2", "STDOUT2", "STDERR2")

        cache_info = Banner.get_cache_info()

        self.assertEqual(cache_info['stdout_host_count'], 2)
        self.assertEqual(cache_info['stderr_host_count'], 2)
        self.assertIn('host1', cache_info['stdout_hosts'])
        self.assertIn('host2', cache_info['stdout_hosts'])
        self.assertIn('host1', cache_info['stderr_hosts'])
        self.assertEqual(cache_info['default_banner'], "NOT_SET_BANNER")

    def test_determine_banners_for_hosts(self):
        """Test determine_banners_for_hosts method."""
        # Set up some cached banners
        Banner.set_banner_for_host("host1", "STDOUT1", "STDERR1")

        # Test with mixed cached and uncached hosts
        hosts = ["host1", "host2"]
        results = Banner.determine_banners_for_hosts(hosts)

        self.assertIn("host1", results)
        self.assertIn("host2", results)
        self.assertEqual(results["host1"], ("STDOUT1", "STDERR1"))

    def test_thread_safety(self):
        """Test thread safety of Banner operations."""
        import threading
        import time

        # Set up a banner
        Banner.set_banner_for_host("testhost", "STDOUT_BANNER", "STDERR_BANNER")

        results = []
        errors = []

        def worker():
            try:
                for i in range(10):
                    banner_result = Banner.remove_banner("testhost", "STDOUT_BANNERMessage{0}STDERR_BANNER".format(i))
                    results.append(banner_result)
                    time.sleep(0.001)  # Small delay to increase chance of race conditions
            except Exception as e:
                errors.append(e)

        # Create multiple threads
        threads = []
        for _ in range(5):
            t = threading.Thread(target=worker)
            threads.append(t)
            t.start()

        # Wait for all threads to complete
        for t in threads:
            t.join()

        # Verify no errors occurred
        self.assertEqual(len(errors), 0)

        # Verify all results are correct
        for result in results:
            self.assertTrue(result.startswith("Message"))
            self.assertNotIn("STDOUT_BANNER", result)
            self.assertNotIn("STDERR_BANNER", result)

    def test_remove_banner_with_special_characters(self):
        """Test remove_banner with banners containing special characters."""
        # Test with various special characters that could cause parsing issues
        special_banner_stdout = "Banner: 'single' \"double\" `backtick` $VAR \\backslash; |pipe| (parens) [brackets] {braces}"
        special_banner_stderr = "Error: &amp; #hash @at %percent *asterisk ?question +plus =equals ~tilde ^caret"
        
        Banner.set_banner_for_host("testhost", special_banner_stdout, special_banner_stderr)
        
        # Test stdout banner removal
        input_string = special_banner_stdout + "Hello World"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Hello World")
        
        # Test stderr banner removal
        input_string = special_banner_stderr + "Error Message"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Error Message")
        
        # Test combined banner removal
        input_string = special_banner_stdout + "Content" + special_banner_stderr
        result = Banner.remove_banner("testhost", input_string)
        self.assertEqual(result, "Content")

    def test_remove_banner_with_whitespace_variations(self):
        """Test remove_banner with banners containing various whitespace characters."""
        # Test with different types of whitespace (Python 2.7 compatible)
        whitespace_banner_stdout = "Banner with\ttabs\nand\rnewlines"
        whitespace_banner_stderr = "   Leading spaces and trailing   "
        
        Banner.set_banner_for_host("testhost", whitespace_banner_stdout, whitespace_banner_stderr)
        
        # Test stdout banner with whitespace
        input_string = whitespace_banner_stdout + "Main Content"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Main Content")
        
        # Test stderr banner with leading/trailing spaces
        input_string = whitespace_banner_stderr + "Error Content"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Error Content")
        
        # Test with multiple consecutive whitespace characters
        multi_space_banner = "Banner    with    multiple    spaces"
        Banner.set_banner_for_host("testhost", multi_space_banner, "")
        input_string = multi_space_banner + "Content"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Content")

    def test_remove_banner_with_mixed_special_whitespace(self):
        """Test remove_banner with banners containing mix of special chars and whitespace."""
        # Complex banner with challenging characters (Python 2.7 safe)
        complex_banner_stdout = "Complex: 'quotes' $VAR\tspecial\n[brackets] &amp;"
        complex_banner_stderr = "   Error: \"double\" |pipe|\r special chars   "
        
        Banner.set_banner_for_host("testhost", complex_banner_stdout, complex_banner_stderr)
        
        # Test stdout complex banner
        input_string = complex_banner_stdout + "Main Output"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Main Output")
        
        # Test stderr complex banner
        input_string = complex_banner_stderr + "Error Output"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Error Output")
        
        # Test combined complex banner removal
        input_string = complex_banner_stdout + "Content Between" + complex_banner_stderr
        result = Banner.remove_banner("testhost", input_string)
        self.assertEqual(result, "Content Between")

    def test_remove_banner_with_json_like_content(self):
        """Test remove_banner with banners containing JSON-like structures."""
        # Test with JSON-like content that could interfere with parsing
        json_banner_stdout = 'JSON: {"key": "value", "array": [1,2,3], "nested": {"bool": true}}'
        json_banner_stderr = 'Config: {"host": "localhost", "port": 5432, "ssl": false}'
        
        Banner.set_banner_for_host("testhost", json_banner_stdout, json_banner_stderr)
        
        # Test stdout JSON banner
        input_string = json_banner_stdout + "Actual Output"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Actual Output")
        
        # Test stderr JSON banner
        input_string = json_banner_stderr + "Actual Error"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Actual Error")

    def test_remove_banner_with_regex_metacharacters(self):
        """Test remove_banner with banners containing regex metacharacters."""
        # Test with characters that have special meaning in regex
        regex_banner_stdout = "Regex: .* + ? ^ $ | \\ ( ) [ ] { }"
        regex_banner_stderr = "Pattern: \\d+ \\w* \\s? [a-z]+ (group)"
        
        Banner.set_banner_for_host("testhost", regex_banner_stdout, regex_banner_stderr)
        
        # Test stdout regex banner
        input_string = regex_banner_stdout + "Normal Content"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Normal Content")
        
        # Test stderr regex banner
        input_string = regex_banner_stderr + "Error Content"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Error Content")

    def test_remove_banner_with_multiline_content(self):
        """Test remove_banner with multiline banners."""
        # Test with multiline banners
        multiline_banner_stdout = "Line 1: Header\nLine 2: Info\nLine 3: Footer"
        multiline_banner_stderr = "Error Line 1\nError Line 2\nError Line 3"
        
        Banner.set_banner_for_host("testhost", multiline_banner_stdout, multiline_banner_stderr)
        
        # Test stdout multiline banner
        input_string = multiline_banner_stdout + "Actual Content"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Actual Content")
        
        # Test stderr multiline banner
        input_string = multiline_banner_stderr + "Actual Error"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Actual Error")

    def test_remove_banner_with_unicode_characters_py27(self):
        """Test remove_banner with banners containing unicode characters (Python 2.7 compatible)."""
        # Test with basic unicode characters (Python 2.7 safe approach)
        try:
            # Use unicode literals for Python 2.7
            unicode_banner_stdout = u"Unicode: caf\u00e9 na\u00efve r\u00e9sum\u00e9"
            unicode_banner_stderr = u"Special: \u00e1\u00e9\u00ed\u00f3\u00fa"
            
            Banner.set_banner_for_host("testhost", unicode_banner_stdout.encode('utf-8'), unicode_banner_stderr.encode('utf-8'))
            
            # Test stdout banner with unicode
            input_string = unicode_banner_stdout.encode('utf-8') + "Regular Content"
            result = Banner.remove_banner_std_out("testhost", input_string)
            self.assertEqual(result, "Regular Content")
            
            # Test stderr banner with unicode
            input_string = unicode_banner_stderr.encode('utf-8') + "Error Message"
            result = Banner.remove_banner_std_err("testhost", input_string)
            self.assertEqual(result, "Error Message")
            
        except (UnicodeDecodeError, UnicodeEncodeError):
            # Skip unicode test if encoding issues occur in Python 2.7
            self.skipTest("Unicode handling not available in this Python 2.7 environment")

    def test_remove_banner_edge_case_empty_and_special(self):
        """Test remove_banner edge cases with empty banners and special combinations."""
        # Test with empty banner and special content
        Banner.set_banner_for_host("testhost", "", "")
        
        special_content = "Content with 'quotes' and $VAR and special chars"
        result = Banner.remove_banner("testhost", special_content)
        self.assertEqual(result, special_content)
        
        # Test with banner that matches part of content
        partial_match_banner = "Partial"
        Banner.set_banner_for_host("testhost", partial_match_banner, "")
        
        content_with_partial = "PartialMatch and more content"
        result = Banner.remove_banner_std_out("testhost", content_with_partial)
        self.assertEqual(result, "Match and more content")

    def test_remove_banner_with_shell_injection_attempts(self):
        """Test remove_banner with banners containing potential shell injection patterns."""
        # Test with patterns that could be used for shell injection
        injection_banner_stdout = "Banner: $(whoami) `date` ; rm -rf / && echo"
        injection_banner_stderr = "Error: | cat /etc/passwd > /tmp/hack"
        
        Banner.set_banner_for_host("testhost", injection_banner_stdout, injection_banner_stderr)
        
        # Test stdout banner with injection patterns
        input_string = injection_banner_stdout + "Safe Content"
        result = Banner.remove_banner_std_out("testhost", input_string)
        self.assertEqual(result, "Safe Content")
        
        # Test stderr banner with injection patterns
        input_string = injection_banner_stderr + "Safe Error"
        result = Banner.remove_banner_std_err("testhost", input_string)
        self.assertEqual(result, "Safe Error")
