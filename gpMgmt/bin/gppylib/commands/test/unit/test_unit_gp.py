#!/usr/bin/env python
#
# Copyright (c) Greenplum Inc 2012. All Rights Reserved. 
#

import unittest
from gppylib.commands.base import CommandResult
from mock import patch, mock_open
import pickle, base64

from gppylib.commands.gp import (is_pid_postmaster, get_postmaster_pid_locally, get_postgres_segment_processes, is_gprecoverseg_running, get_gpsegmentconfigurationfile,
                                 PgCtlStartArgs, PgCtlBackendOptions)


class GpCommandTestCase(unittest.TestCase):

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "1234", "", True, False)])
    def test_is_pid_postmaster_pid_exists(self, mock1, mock2):
        pid = 1234
        datadir = '/data/primary/gpseg0'
        self.assertTrue(is_pid_postmaster(datadir, pid))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False)])
    def test_is_pid_postmaster_pid_doesnt_exists(self, mock1, mock2):
        pid = 1234
        datadir = '/data/primary/gpseg0'
        self.assertFalse(is_pid_postmaster(datadir, pid))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "1234", "", True, False)])
    def test_is_pid_postmaster_pid_as_string(self, mock1, mock2):
        pid = '1234'
        datadir = '/data/primary/gpseg0'
        self.assertTrue(is_pid_postmaster(datadir, pid))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False)])
    def test_is_pid_postmaster_no_result(self, mock1, mock2):
        pid = '1234'
        datadir = None
        self.assertFalse(is_pid_postmaster(datadir, pid))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(127, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False)])
    def test_is_pid_postmaster_no_pgrep(self, mock1, mock2):
        pid = '1234'
        datadir = '/data/primary/gpseg0' 
        self.assertTrue(is_pid_postmaster(datadir, pid))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(127, "", "", False, False),
                                                                   CommandResult(0, "", "", True, False)])
    def test_is_pid_postmaster_no_pwdx(self, mock1, mock2):
        pid = '1234'
        datadir = '/data/primary/gpseg0' 
        self.assertTrue(is_pid_postmaster(datadir, pid))

    @patch('gppylib.commands.gp.Command.run', side_effect=[None, None, Exception('Error')]) 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(1, "", "", False, False)])
    def test_is_pid_postmaster_pgrep_failed(self, mock1, mock2):
        pid = '1234'
        datadir = '/data/primary/gpseg0' 
        self.assertTrue(is_pid_postmaster(datadir, pid))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "1234", "", True, False)])
    def test_is_pid_postmaster_pid_exists_remote(self, mock1, mock2):
        pid = 1234
        datadir = '/data/primary/gpseg0'
        remoteHost = 'smdw'
        self.assertTrue(is_pid_postmaster(datadir, pid, remoteHost=remoteHost))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False)])
    def test_is_pid_postmaster_pid_doesnt_exists_remote(self, mock1, mock2):
        pid = 1234
        datadir = '/data/primary/gpseg0'
        remoteHost = 'smdw'
        self.assertFalse(is_pid_postmaster(datadir, pid, remoteHost=remoteHost))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "1234", "", True, False)])
    def test_is_pid_postmaster_pid_as_string_remote(self, mock1, mock2):
        pid = '1234'
        datadir = '/data/primary/gpseg0'
        remoteHost = 'smdw'
        self.assertTrue(is_pid_postmaster(datadir, pid, remoteHost=remoteHost))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False)])
    def test_is_pid_postmaster_no_result_remote(self, mock1, mock2):
        pid = '1234'
        datadir = None
        remoteHost = 'smdw'
        self.assertFalse(is_pid_postmaster(datadir, pid, remoteHost=remoteHost))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(127, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False)])
    def test_is_pid_postmaster_no_pgrep_remote(self, mock1, mock2):
        pid = '1234'
        datadir = '/data/primary/gpseg0' 
        remoteHost = 'smdw'
        self.assertTrue(is_pid_postmaster(datadir, pid, remoteHost=remoteHost))

    @patch('gppylib.commands.gp.Command.run') 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(127, "", "", False, False),
                                                                   CommandResult(0, "", "", True, False)])
    def test_is_pid_postmaster_no_pwdx_remote(self, mock1, mock2):
        pid = '1234'
        datadir = '/data/primary/gpseg0' 
        remoteHost = 'smdw'
        self.assertTrue(is_pid_postmaster(datadir, pid, remoteHost=remoteHost))

    @patch('gppylib.commands.gp.Command.run', side_effect=[None, None, Exception('Error')]) 
    @patch('gppylib.commands.gp.Command.get_results', side_effect=[CommandResult(0, "", "", True, False),
                                                                   CommandResult(0, "", "", True, False),
                                                                   CommandResult(1, "", "", False, False)])
    def test_is_pid_postmaster_pgrep_failed_remote(self, mock1, mock2):
        pid = '1234'
        datadir = '/data/primary/gpseg0' 
        remoteHost = 'smdw'
        self.assertTrue(is_pid_postmaster(datadir, pid, remoteHost=remoteHost))

    @patch('gppylib.commands.gp.Command.run')
    @patch('gppylib.commands.gp.Command.get_results', return_value=CommandResult(0, "1234", "", True, False))
    def test_get_postmaster_pid_locally(self, mock1, mock2):
        self.assertEqual(get_postmaster_pid_locally('/tmp'), 1234)

    @patch('gppylib.commands.gp.Command.run', side_effect=Exception('Error'))
    def test_get_postmaster_pid_locally_error(self, mock1):
        self.assertEqual(get_postmaster_pid_locally('/tmp'), -1)

    @patch('gppylib.commands.gp.Command.run', return_value=CommandResult(0, "", "", True, False))
    def test_get_postmaster_pid_locally_empty(self, mock1):
        self.assertEqual(get_postmaster_pid_locally('/tmp'), -1)

    @patch('gppylib.commands.gp.getPostmasterPID', return_value=-1)
    def test_get_postgres_segment_processes_no_postmaster(self, mock1):
        result = get_postgres_segment_processes('/data/primary/gpseg0', 'sdw1')
        self.assertEqual(result, [])

    @patch('gppylib.commands.gp.getPostmasterPID', return_value=1234)
    @patch('gppylib.commands.gp.Command.run')
    @patch('gppylib.commands.gp.Command.get_results', return_value=CommandResult(0, b"\n111\n222\n333", b"", True, False))
    def test_get_postgres_segment_processes_succeeds(self, mock1, mock2, mock3):
        result = get_postgres_segment_processes('/data/primary/gpseg0', 'sdw1')
        self.assertEqual(result, [1234, 111, 222, 333])

    @patch('gppylib.commands.gp.getPostmasterPID', return_value=1234)
    @patch('gppylib.commands.gp.Command.run')
    @patch('gppylib.commands.gp.Command.get_results', return_value=CommandResult(0, b"\n111\nabc\n222\n", b"", True, False))
    def test_get_postgres_segment_processes_with_str_pgrep_output(self, mock1, mock2, mock3):
        result = get_postgres_segment_processes('/data/primary/gpseg0', 'sdw1')
        self.assertEqual(result, [1234, 111, 222])

    @patch('gppylib.commands.gp.getPostmasterPID', return_value=1234)
    @patch('gppylib.commands.gp.Command.run')
    @patch('gppylib.commands.gp.Command.get_results', return_value=CommandResult(1, b"", b"", False, False))
    def test_get_postgres_segment_processes_when_pgrep_fails(self, mock1, mock2, mock3):
        result = get_postgres_segment_processes('/data/primary/gpseg0', 'sdw1')
        self.assertEqual(result, [1234])

    @patch('gppylib.commands.gp.check_pid', return_value=True)
    @patch('gppylib.commands.gp.get_masterdatadir')
    @patch("__builtin__.open", new_callable=mock_open, read_data="123")
    def test_is_gprecoverseg_running_succeeds(self, mock_file, mock1, mock2):
        result = is_gprecoverseg_running()
        mock2.assert_called_once_with('123')
        self.assertTrue(result)

    @patch('gppylib.commands.gp.check_pid')
    @patch('gppylib.commands.gp.get_masterdatadir', return_value='/invalid/path/')
    def test_is_gprecoverseg_running_when_pidfile_does_not_exists(self, mock1, mock2):
        result = is_gprecoverseg_running()
        self.assertFalse(result)
        self.assertFalse(mock2.called)

    raw_guc_value = base64.urlsafe_b64encode(pickle.dumps("'\/usr\/local\/gpdb\/gp_segment_configuration' # some comment "))
    @patch('gppylib.commands.gp.Command.run')
    @patch('gppylib.commands.gp.Command.get_results', return_value=CommandResult(0, raw_guc_value, b"", True, False))
    def test_get_gpsegmentconfigurationfile(self, mock1, mock2):
        expected_value = "/usr/local/gpdb/gp_segment_configuration"
        self.assertEqual(get_gpsegmentconfigurationfile(), expected_value)

    def test_pgctl_start_args_with_env_vars(self):
        """Test that PgCtlStartArgs includes environment variables in the command"""
        datadir = "/data1/master/gpseg-1"
        backend_options = PgCtlBackendOptions(5432).set_master(False)
        backend = str(backend_options)
        era = 123
        env_vars = {
            "CUSTOM_VAR": "custom_value",
            "ANOTHER_VAR": "another_value",
            "PATH": "/custom/path"
        }

        args = PgCtlStartArgs(datadir, backend, era, None, None, True, 600, env_vars=env_vars)
        command_str = str(args)

        # Verify that all environment variables are included in the command
        self.assertIn("CUSTOM_VAR=custom_value", command_str)
        self.assertIn("ANOTHER_VAR=another_value", command_str)
        self.assertIn("PATH=/custom/path", command_str)

        # Verify that default environment variables are still present
        self.assertIn("GPSESSID=0000000000", command_str)
        self.assertIn("GPERA=123", command_str)

        # Verify the command starts with 'env'
        self.assertTrue(command_str.startswith("env "))

    def test_pgctl_start_args_env_vars_sorted(self):
        """Test that environment variables are sorted in the command"""
        datadir = "/data1/master/gpseg-1"
        backend_options = PgCtlBackendOptions(5432).set_master(False)
        backend = str(backend_options)
        era = 123
        env_vars = {
            "Z_VAR": "z_value",
            "A_VAR": "a_value",
            "M_VAR": "m_value"
        }

        args = PgCtlStartArgs(datadir, backend, era, None, None, True, 600, env_vars=env_vars)
        command_str = str(args)

        # Find positions of environment variables in the command
        a_pos = command_str.find("A_VAR=a_value")
        m_pos = command_str.find("M_VAR=m_value")
        z_pos = command_str.find("Z_VAR=z_value")

        # Verify they appear in sorted order
        self.assertTrue(a_pos < m_pos < z_pos,
                        "Environment variables should be sorted alphabetically")

    def test_pgctl_start_args_without_env_vars(self):
        """Test that PgCtlStartArgs works correctly when no env_vars are provided"""
        datadir = "/data1/master/gpseg-1"
        backend_options = PgCtlBackendOptions(5432).set_master(False)
        backend = str(backend_options)
        era = 123

        args = PgCtlStartArgs(datadir, backend, era, None, None, True, 600, env_vars=None)
        command_str = str(args)

        # Verify that default environment variables are present
        self.assertIn("GPSESSID=0000000000", command_str)
        self.assertIn("GPERA=123", command_str)

        # Verify the command starts with 'env'
        self.assertTrue(command_str.startswith("env "))

        # Verify the command contains the expected pg_ctl components
        self.assertIn("$GPHOME/bin/pg_ctl", command_str)
        self.assertIn("-D /data1/master/gpseg-1", command_str)
        self.assertIn("start", command_str)


if __name__ == '__main__':
    unittest.main()
