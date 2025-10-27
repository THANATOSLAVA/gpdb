from mock import *
from .gp_unittest import *
from gppylib.utils import check_path_in_list, chunk_files

class UtilsFunctionsTest(GpTestCase):
    def test_check_path_in_list_returns_false(self):
        self.assertFalse(check_path_in_list("/tmp/testfile.txt", ['testfile','testfile1.txt']))

    def test_check_path_in_list_returns_true_if_cotains_xlogtemp(self):
        self.assertTrue(check_path_in_list("/tmp/xlogtemp.12345", ['testfile','testfile1.txt']))

    def test_check_path_in_list_returns_true(self):
        self.assertTrue(check_path_in_list("/tmp/testfile2.txt", ['testfile2.txt','testfile1.txt']))

    def test_check_path_in_list_xlogtemp_various_formats(self):
        """Test xlogtemp detection with various file path formats"""
        # Should match xlogtemp files with digits
        self.assertTrue(check_path_in_list("xlogtemp.3962", []))

        # Should match xlogtemp files in subdirectories
        self.assertTrue(check_path_in_list("pg_wal/xlogtemp.3962", []))

        # Should NOT match files that don't follow xlogtemp pattern
        self.assertFalse(check_path_in_list("logtemp.3962", []))  # Missing 'x' prefix
        self.assertFalse(check_path_in_list("xlogtemp", []))
        self.assertFalse(check_path_in_list("xlogtemp.txt", []))

    def test_chunk_files(self):
        self.assertEqual(list(chunk_files(['file1.txt','file2.txt','file3.txt','file4.txt','file5.txt','file6.txt','file7.txt','file8.txt'], 5)),
                        [['file1.txt','file2.txt','file3.txt','file4.txt','file5.txt'],['file6.txt','file7.txt','file8.txt']])