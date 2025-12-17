from . import redirect_stderr
from mock import call, Mock, patch, ANY
import sys

from .gp_unittest import GpTestCase, FakeCursor
import gpsegrecovery
from gpsegrecovery import SegRecovery, DifferentialRecovery
import gppylib
from gppylib import gplog
from gppylib.gparray import Segment
from gppylib.recoveryinfo import RecoveryInfo, RecoveryErrorType
from gppylib.commands.base import ExecutionError, REMOTE, LOCAL
from gppylib.commands.unix import Rsync


class IncrementalRecoveryTestCase(GpTestCase):
    def setUp(self):
        self.maxDiff = None
        self.mock_logger = Mock()
        self.apply_patches([
            patch('gpsegrecovery.ModifyConfSetting', return_value=Mock()),
            patch('gpsegrecovery.start_segment', return_value=Mock()),
            patch('gppylib.commands.pg.PgRewind.__init__', return_value=None),
            patch('gppylib.commands.pg.PgRewind.run')
        ])
        self.mock_pgrewind_run = self.get_mock_from_apply_patch('run')
        self.mock_pgrewind_init = self.get_mock_from_apply_patch('__init__')
        self.mock_pgrewind_modifyconfsetting = self.get_mock_from_apply_patch('ModifyConfSetting')

        p = Segment.initFromString("1|0|p|p|s|u|sdw1|sdw1|40000|/data/primary0")
        m = Segment.initFromString("2|0|m|m|s|u|sdw2|sdw2|50000|/data/mirror0")
        self.seg_recovery_info = RecoveryInfo(m.getSegmentDataDirectory(),
                                              m.getSegmentPort(),
                                              m.getSegmentDbId(),
                                              p.getSegmentHostName(),
                                              p.getSegmentPort(),
                                              p.getSegmentDataDirectory(),
                                              False, False, '/tmp/test_progress_file')
        self.era = '1234_20211110'

        self.incremental_recovery_cmd = gpsegrecovery.IncrementalRecovery(
            name='test incremental recovery', recovery_info=self.seg_recovery_info,
            logger=self.mock_logger, era=self.era)

    def tearDown(self):
        super(IncrementalRecoveryTestCase, self).tearDown()

    def _assert_cmd_failed(self, expected_stderr):
        self.assertEqual(1, self.incremental_recovery_cmd.get_results().rc)
        self.assertEqual('', self.incremental_recovery_cmd.get_results().stdout)
        self.assertItemsEqual(expected_stderr, self.incremental_recovery_cmd.get_results().stderr)
        self.assertEqual(False, self.incremental_recovery_cmd.get_results().wasSuccessful())

    def test_incremental_run_passes(self):
        self.incremental_recovery_cmd.run()
        self.assertEqual(1, self.mock_pgrewind_init.call_count)
        expected_init_args = call('rewind dbid: 2', '/data/mirror0',
                                  'sdw1', 40000, '/tmp/test_progress_file')
        self.assertEqual(expected_init_args, self.mock_pgrewind_init.call_args)
        self.assertEqual(1, self.mock_pgrewind_run.call_count)
        self.assertEqual(1, self.mock_pgrewind_modifyconfsetting.call_count)
        self.assertEqual(call(validateAfter=True), self.mock_pgrewind_run.call_args)
        logger_call_args = [call('Running pg_rewind with progress output temporarily in /tmp/test_progress_file'),
                            call('Successfully ran pg_rewind for dbid: 2'),
                            call("Updating /data/mirror0/postgresql.conf")]
        self.assertEqual(logger_call_args, self.mock_logger.info.call_args_list)
        gpsegrecovery.start_segment.assert_called_once_with(self.seg_recovery_info, self.mock_logger, self.era)

    def test_incremental_run_exception(self):
        self.mock_pgrewind_run.side_effect = [Exception('pg_rewind failed')]
        self.incremental_recovery_cmd.run()
        self.assertEqual(1, self.mock_pgrewind_init.call_count)
        expected_init_args = call('rewind dbid: 2', '/data/mirror0',
                                  'sdw1', 40000, '/tmp/test_progress_file')
        self.assertEqual(expected_init_args, self.mock_pgrewind_init.call_args)
        self.assertEqual(1, self.mock_pgrewind_run.call_count)
        self.assertEqual(call(validateAfter=True), self.mock_pgrewind_run.call_args)
        self.assertEqual([call('Running pg_rewind with progress output temporarily in /tmp/test_progress_file')],
                         self.mock_logger.info.call_args_list)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self._assert_cmd_failed('{"error_type": "incremental", "error_msg": "pg_rewind failed", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')

    def test_logger_info_exception(self):
        self.mock_logger.info.side_effect = [Exception('logger exception')]
        self.incremental_recovery_cmd.run()
        self.assertEqual(0, self.mock_pgrewind_init.call_count)
        self.assertEqual(0, self.mock_pgrewind_run.call_count)
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self._assert_cmd_failed('{"error_type": "default", "error_msg": "logger exception", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')

    def test_incremental_start_segment_exception(self):
        gpsegrecovery.start_segment.side_effect = [Exception('pg_ctl start failed')]
        self.incremental_recovery_cmd.run()

        self.assertEqual(1, self.mock_pgrewind_init.call_count)
        self.assertEqual(1, self.mock_pgrewind_run.call_count)
        logger_call_args = [call('Running pg_rewind with progress output temporarily in /tmp/test_progress_file'),
                            call('Successfully ran pg_rewind for dbid: 2'),
                            call("Updating /data/mirror0/postgresql.conf")]
        self.assertEqual(logger_call_args, self.mock_logger.info.call_args_list)
        gpsegrecovery.start_segment.assert_called_once_with(self.seg_recovery_info, self.mock_logger, self.era)
        self._assert_cmd_failed('{"error_type": "start", "error_msg": "pg_ctl start failed", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')

    def test_incremental_modify_conf_setting_exception(self):
        self.mock_pgrewind_modifyconfsetting.side_effect = [Exception('modify conf port failed'), Mock()]
        self.incremental_recovery_cmd.run()

        self.assertEqual(1, self.mock_pgrewind_init.call_count)
        self.assertEqual(1, self.mock_pgrewind_run.call_count)
        self.mock_pgrewind_modifyconfsetting.assert_called_once_with('Updating %s/postgresql.conf' % self.seg_recovery_info.target_datadir,
                                                                     "{}/{}".format(self.seg_recovery_info.target_datadir, 'postgresql.conf'),
                                                                     'port', self.seg_recovery_info.target_port, optType='number')
        self.assertEqual(1, self.mock_pgrewind_modifyconfsetting.call_count)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self._assert_cmd_failed('{"error_type": "update", "error_msg": "modify conf port failed", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')



class FullRecoveryTestCase(GpTestCase):
    def setUp(self):
        # TODO should we mock the set_recovery_cmd_results decorator and not worry about
        # testing the command results in this test class
        self.maxDiff = None
        self.mock_logger = Mock(spec=['log', 'info', 'debug', 'error', 'warn', 'exception'])
        self.apply_patches([
            patch('gpsegrecovery.ModifyConfSetting', return_value=Mock()),
            patch('gpsegrecovery.start_segment', return_value=Mock()),
            patch('gpsegrecovery.PgBaseBackup.__init__', return_value=None),
            patch('gpsegrecovery.PgBaseBackup.run')
        ])
        self.mock_pgbasebackup_run = self.get_mock_from_apply_patch('run')
        self.mock_pgbasebackup_init = self.get_mock_from_apply_patch('__init__')
        self.mock_pgbasebackup_modifyconfsetting = self.get_mock_from_apply_patch('ModifyConfSetting')

        p = Segment.initFromString("1|0|p|p|s|u|sdw1|sdw1|40000|/data/primary0")
        m = Segment.initFromString("2|0|m|m|s|u|sdw2|sdw2|50000|/data/mirror0")
        self.seg_recovery_info = RecoveryInfo(m.getSegmentDataDirectory(),
                                              m.getSegmentPort(),
                                              m.getSegmentDbId(),
                                              p.getSegmentHostName(),
                                              p.getSegmentPort(),
                                              p.getSegmentDataDirectory(),
                                              True, False, '/tmp/test_progress_file')
        self.era = '1234_20211110'
        self.full_recovery_cmd = gpsegrecovery.FullRecovery(
            name='test full recovery', recovery_info=self.seg_recovery_info,
            forceoverwrite=True, logger=self.mock_logger, era=self.era)

    def tearDown(self):
        super(FullRecoveryTestCase, self).tearDown()

    def _assert_basebackup_runs(self, expected_init_args):
        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual(expected_init_args, self.mock_pgbasebackup_init.call_args)
        self.assertEqual(1, self.mock_pgbasebackup_run.call_count)
        self.assertEqual(1, self.mock_pgbasebackup_modifyconfsetting.call_count)
        self.assertEqual(call(validateAfter=True), self.mock_pgbasebackup_run.call_args)
        expected_logger_info_args = [call('Running pg_basebackup with progress output temporarily in /tmp/test_progress_file'),
                                     call("Successfully ran pg_basebackup for dbid: 2"),
                                     call("Updating /data/mirror0/postgresql.conf")]
        self.assertEqual(expected_logger_info_args, self.mock_logger.info.call_args_list)

        gpsegrecovery.start_segment.assert_called_once_with(self.seg_recovery_info, self.mock_logger, self.era)

    def _assert_cmd_passed(self):
        self.assertEqual(0, self.full_recovery_cmd.get_results().rc)
        self.assertEqual('', self.full_recovery_cmd.get_results().stdout)
        self.assertEqual('', self.full_recovery_cmd.get_results().stderr)
        self.assertEqual(True, self.full_recovery_cmd.get_results().wasSuccessful())

    def _assert_cmd_failed(self, expected_stderr):
        self.assertEqual(1, self.full_recovery_cmd.get_results().rc)
        self.assertEqual('', self.full_recovery_cmd.get_results().stdout)
        self.assertItemsEqual(expected_stderr, self.full_recovery_cmd.get_results().stderr)
        self.assertEqual(False, self.full_recovery_cmd.get_results().wasSuccessful())

    def test_basebackup_run_passes(self):
        self.full_recovery_cmd.run()

        expected_init_args1 = call("/data/mirror0", "sdw1", '40000', replication_slot_name='internal_wal_replication_slot',
                                   forceoverwrite=True, target_gp_dbid=2, progress_file='/tmp/test_progress_file')

        self._assert_basebackup_runs(expected_init_args1)
        self._assert_cmd_passed()

    def test_basebackup_run_no_forceoverwrite_passes(self):
        self.full_recovery_cmd.forceoverwrite = False

        self.full_recovery_cmd.run()

        expected_init_args1 = call("/data/mirror0", "sdw1", '40000', replication_slot_name='internal_wal_replication_slot',
                                   forceoverwrite=False, target_gp_dbid=2, progress_file='/tmp/test_progress_file')
        self._assert_basebackup_runs(expected_init_args1)
        self._assert_cmd_passed()

    def test_basebackup_run_exception(self):
        self.mock_pgbasebackup_run.side_effect = [Exception('backup failed once')]

        self.full_recovery_cmd.run()

        expected_init_args1 = call("/data/mirror0", "sdw1", '40000', replication_slot_name='internal_wal_replication_slot',
                                   forceoverwrite=True, target_gp_dbid=2, progress_file='/tmp/test_progress_file')
        self.assertEqual([expected_init_args1], self.mock_pgbasebackup_init.call_args_list)
        self.assertEqual([call(validateAfter=True)], self.mock_pgbasebackup_run.call_args_list)
        self.assertEqual([call('Running pg_basebackup with progress output temporarily in /tmp/test_progress_file')],
                         self.mock_logger.info.call_args_list)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self._assert_cmd_failed('{"error_type": "full", "error_msg": "backup failed once", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')

    def test_basebackup_run_no_forceoverwrite_run_exception(self):
        self.mock_pgbasebackup_run.side_effect = [Exception('backup failed once')]
        self.full_recovery_cmd.forceoverwrite = False

        self.full_recovery_cmd.run()

        expected_init_args1 = call("/data/mirror0", "sdw1", '40000', replication_slot_name='internal_wal_replication_slot',
                                   forceoverwrite=False, target_gp_dbid=2, progress_file='/tmp/test_progress_file')
        self.assertEqual([expected_init_args1], self.mock_pgbasebackup_init.call_args_list)
        self.assertEqual(1, self.mock_pgbasebackup_run.call_count)
        self.assertEqual([call(validateAfter=True)], self.mock_pgbasebackup_run.call_args_list)
        self.assertEqual([call('Running pg_basebackup with progress output temporarily in /tmp/test_progress_file')],
                         self.mock_logger.info.call_args_list)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self._assert_cmd_failed('{"error_type": "full", "error_msg": "backup failed once", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')

    def test_basebackup_init_exception(self):
        self.mock_pgbasebackup_init.side_effect = [Exception('backup init failed')]

        self.full_recovery_cmd.run()
        expected_init_args = call("/data/mirror0", "sdw1", '40000', replication_slot_name='internal_wal_replication_slot',
                                  forceoverwrite=True, target_gp_dbid=2, progress_file='/tmp/test_progress_file')
        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual(expected_init_args, self.mock_pgbasebackup_init.call_args)
        self.assertEqual(0, self.mock_pgbasebackup_run.call_count)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self.assertEqual(0, self.mock_logger.exception.call_count)
        self._assert_cmd_failed('{"error_type": "full", "error_msg": "backup init failed", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')

    def test_basebackup_start_segment_exception(self):
        gpsegrecovery.start_segment.side_effect = [Exception('pg_ctl start failed'), Mock()]

        self.full_recovery_cmd.run()
        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual(1, self.mock_pgbasebackup_run.call_count)
        gpsegrecovery.start_segment.assert_called_once_with(self.seg_recovery_info, self.mock_logger, self.era)
        self._assert_cmd_failed('{"error_type": "start", "error_msg": "pg_ctl start failed", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')

    def test_basebackup_modify_conf_setting_exception(self):
        self.mock_pgbasebackup_modifyconfsetting.side_effect = [Exception('modify conf port failed'), Mock()]
        self.full_recovery_cmd.run()

        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual(1, self.mock_pgbasebackup_run.call_count)
        self.mock_pgbasebackup_modifyconfsetting.assert_called_once_with('Updating %s/postgresql.conf' % self.seg_recovery_info.target_datadir,
                                                                          "{}/{}".format(self.seg_recovery_info.target_datadir, 'postgresql.conf'),
                                                                          'port', self.seg_recovery_info.target_port, optType='number')
        self.assertEqual(1, self.mock_pgbasebackup_modifyconfsetting.call_count)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self._assert_cmd_failed('{"error_type": "update", "error_msg": "modify conf port failed", "dbid": 2, ' \
                                '"datadir": "/data/mirror0", "port": 50000, "progress_file": "/tmp/test_progress_file"}')

class SegRecoveryTestCase(GpTestCase):
    def setUp(self):
        self.maxDiff = None
        self.mock_logger = Mock(spec=['log', 'info', 'debug', 'error', 'warn', 'exception'])
        self.full_r1 = RecoveryInfo('target_data_dir1', 5001, 1, 'source_hostname1',
                                    6001, 'source_datadair1', True, False, '/tmp/progress_file1')
        self.incr_r1 = RecoveryInfo('target_data_dir2', 5002, 2, 'source_hostname2',
                                    6002, 'source_datadir2', False, False, '/tmp/progress_file2')
        self.full_r2 = RecoveryInfo('target_data_dir3', 5003, 3, 'source_hostname3',
                                    6003, 'source_datadir3', True, False, '/tmp/progress_file3')
        self.incr_r2 = RecoveryInfo('target_data_dir4', 5004, 4, 'source_hostname4',
                                    6004, 'source_datadir4', False, False, '/tmp/progress_file4')
        self.diff_r1 = RecoveryInfo('target_data_dir5', 5005, 5, 'source_hostname5',
                                    6005, 'source_datadir5', False, True, '/tmp/progress_file5')
        self.diff_r2 = RecoveryInfo('target_data_dir6', 5006, 6, 'source_hostname6',
                                    6006, 'source_datadir6', False, True, '/tmp/progress_file6')
        self.era = '1234_2021110'
        self.parallel_rsync_degree = 64

        self.apply_patches([
            patch('gpsegrecovery.SegmentStart.__init__', return_value=None),
            patch('gpsegrecovery.SegmentStart.run'),
        ])
        self.mock_segment_start_init = self.get_mock_from_apply_patch('__init__')

    def tearDown(self):
        super(SegRecoveryTestCase, self).tearDown()

    @patch('gppylib.commands.pg.PgRewind.__init__', return_value=None)
    @patch('gppylib.commands.pg.PgRewind.run')
    @patch('gpsegrecovery.PgBaseBackup.__init__', return_value=None)
    @patch('gpsegrecovery.PgBaseBackup.run')
    def test_complete_workflow(self, mock_pgbasebackup_run, mock_pgbasebackup_init, mock_pgrewind_run, mock_pgrewind_init):
        mix_confinfo = gppylib.recoveryinfo.serialize_list([
            self.full_r1, self.incr_r2])
        sys.argv = ['gpsegrecovery', '-l', '/tmp/logdir', '--era', '{}'.format(self.era), '-c {}'.format(mix_confinfo)]
        with redirect_stderr() as buf:
            with self.assertRaises(SystemExit) as ex:
                SegRecovery().main()
        self.assertEqual('', buf.getvalue().strip())
        self.assertEqual(0, ex.exception.code)
        self.assertEqual(1, mock_pgrewind_run.call_count)
        self.assertEqual(1, mock_pgrewind_init.call_count)
        self.assertEqual(1, mock_pgbasebackup_run.call_count)
        self.assertEqual(1, mock_pgbasebackup_init.call_count)
        self.assertRegexpMatches(gplog.get_logfile(), '/gpsegrecovery.py_\d+\.log')

    @patch('gppylib.commands.pg.PgRewind.__init__', return_value=None)
    @patch('gppylib.commands.pg.PgRewind.run')
    @patch('gpsegrecovery.PgBaseBackup.__init__', return_value=None)
    @patch('gpsegrecovery.PgBaseBackup.run')
    def test_complete_workflow_exception(self, mock_pgbasebackup_run, mock_pgbasebackup_init, mock_pgrewind_run,
                                         mock_pgrewind_init):
        mock_pgrewind_run.side_effect = [Exception('pg_rewind failed')]
        mock_pgbasebackup_run.side_effect = [Exception('pg_basebackup failed once')]
        mix_confinfo = gppylib.recoveryinfo.serialize_list([
            self.full_r1, self.incr_r2])
        sys.argv = ['gpsegrecovery', '-l', '/tmp/logdir', '--era={}'.format(self.era), '-c {}'.format(mix_confinfo)]
        with redirect_stderr() as buf:
            with self.assertRaises(SystemExit) as ex:
                SegRecovery().main()

        self.assertItemsEqual('[{"error_type": "incremental", "error_msg": "pg_rewind failed", "dbid": 4, "datadir": "target_data_dir4", '
                              '"port": 5004, "progress_file": "/tmp/progress_file4"} , '
                              '{"error_type": "full", "error_msg": "pg_basebackup failed once", "dbid": 1,'
                              '"datadir": "target_data_dir1", "port": 5001, "progress_file": "/tmp/progress_file1"}]',
                                buf.getvalue().strip())

        self.assertEqual(1, ex.exception.code)
        self.assertEqual(1, mock_pgrewind_run.call_count)
        self.assertEqual(1, mock_pgrewind_init.call_count)
        self.assertEqual(1, mock_pgbasebackup_run.call_count)
        self.assertEqual(1, mock_pgbasebackup_init.call_count)
        self.assertRegexpMatches(gplog.get_logfile(), '/gpsegrecovery.py_\d+\.log')

    @patch('recovery_base.gplog.setup_tool_logging')
    @patch('recovery_base.RecoveryBase.main')
    @patch('gpsegrecovery.SegRecovery.get_recovery_cmds')
    def test_get_recovery_cmds_is_called(self, mock_get_recovery_cmds, mock_recovery_base_main, mock_logger):
        mix_confinfo = gppylib.recoveryinfo.serialize_list([self.full_r1, self.incr_r2])
        sys.argv = ['gpsegrecovery', '-l', '/tmp/logdir', '--era={}'.format(self.era), '-f',
                    '-c {}'.format(mix_confinfo)]
        SegRecovery().main()
        mock_get_recovery_cmds.assert_called_once_with([self.full_r1, self.incr_r2], True, mock_logger.return_value,
                                                       self.era, self.parallel_rsync_degree)
        mock_recovery_base_main.assert_called_once_with(mock_get_recovery_cmds.return_value)

    def _assert_validation_full_call(self, cmd, expected_recovery_info,
                                     expected_forceoverwrite=False):
        self.assertTrue(
            isinstance(cmd, gpsegrecovery.FullRecovery))
        self.assertIn('pg_basebackup', cmd.name)
        self.assertEqual(expected_recovery_info, cmd.recovery_info)
        self.assertEqual(expected_forceoverwrite, cmd.forceoverwrite)
        self.assertEqual(self.era, cmd.era)
        self.assertEqual(self.mock_logger, cmd.logger)

    def _assert_setup_incr_call(self, cmd, expected_recovery_info):
        self.assertTrue(
            isinstance(cmd, gpsegrecovery.IncrementalRecovery))
        self.assertIn('pg_rewind', cmd.name)
        self.assertEqual(expected_recovery_info, cmd.recovery_info)
        self.assertEqual(self.era, cmd.era)
        self.assertEqual(self.mock_logger, cmd.logger)

    def _assert_setup_diff_call(self, cmd, expected_recovery_info):
        self.assertTrue(
            isinstance(cmd, gpsegrecovery.DifferentialRecovery))
        self.assertIn('rsync', cmd.name)
        self.assertEqual(expected_recovery_info, cmd.recovery_info)
        self.assertEqual(self.era, cmd.era)
        self.assertEqual(self.mock_logger, cmd.logger)

    def test_empty_recovery_info_list(self):
        cmd_list = SegRecovery().get_recovery_cmds([], False, None, self.era, self.parallel_rsync_degree)
        self.assertEqual([], cmd_list)

    def test_get_recovery_cmds_full_recoveryinfo(self):
        cmd_list = SegRecovery().get_recovery_cmds([self.full_r1, self.full_r2], False, self.mock_logger, self.era, self.parallel_rsync_degree)
        self._assert_validation_full_call(cmd_list[0], self.full_r1)
        self._assert_validation_full_call(cmd_list[1], self.full_r2)

    def test_get_recovery_cmds_incr_recoveryinfo(self):
        cmd_list = SegRecovery().get_recovery_cmds([self.incr_r1, self.incr_r2], False, self.mock_logger, self.era, self.parallel_rsync_degree)
        self._assert_setup_incr_call(cmd_list[0], self.incr_r1)
        self._assert_setup_incr_call(cmd_list[1], self.incr_r2)

    def test_get_recovery_cmds_diff_recoveryinfo(self):
        cmd_list = SegRecovery().get_recovery_cmds([self.diff_r1, self.diff_r2], False, self.mock_logger, self.era, self.parallel_rsync_degree)
        self._assert_setup_diff_call(cmd_list[0], self.diff_r1)
        self._assert_setup_diff_call(cmd_list[1], self.diff_r2)

    def test_get_recovery_cmds_mix_recoveryinfo(self):
        cmd_list = SegRecovery().get_recovery_cmds([self.full_r1, self.incr_r2, self.diff_r1], False, self.mock_logger, self.era, self.parallel_rsync_degree)
        self._assert_validation_full_call(cmd_list[0], self.full_r1)
        self._assert_setup_incr_call(cmd_list[1], self.incr_r2)
        self._assert_setup_diff_call(cmd_list[2], self.diff_r1)

    def test_get_recovery_cmds_mix_recoveryinfo_forceoverwrite(self):
        cmd_list = SegRecovery().get_recovery_cmds([self.full_r1, self.incr_r2, self.diff_r1], True, self.mock_logger, self.era, self.parallel_rsync_degree)
        self._assert_validation_full_call(cmd_list[0], self.full_r1,
                                          expected_forceoverwrite=True)
        self._assert_setup_incr_call(cmd_list[1], self.incr_r2)
        self._assert_setup_diff_call(cmd_list[2], self.diff_r1)

    @patch('gpsegrecovery.SegmentStart.__init__', return_value=None)
    @patch('gpsegrecovery.SegmentStart.run')
    def test_start_segment_passes(self, mock_run, mock_init):
        gpsegrecovery.start_segment(self.full_r1, self.mock_logger, self.era)

        #TODO assert for args of this function
        mock_init.assert_called_once()
        self.assertEqual(1, self.mock_logger.info.call_count)
        mock_run.assert_called_once_with(validateAfter=True)


class DifferentialRecoveryClsTestCase(GpTestCase):
    def setUp(self):
        self.mock_logger = Mock(spec=['log', 'info', 'debug', 'error', 'warn', 'warning', 'exception'])
        self.apply_patches([
               patch('gppylib.commands.unix.Rsync.__init__', return_value=None),
               patch('gppylib.commands.unix.Rsync.run'),
               patch('gppylib.db.dbconn.connect', autospec=True)
        ])

        self.mock_rsync_init = self.get_mock_from_apply_patch('__init__')
        self.mock_rsync_run = self.get_mock_from_apply_patch('run')

        p = Segment.initFromString("1|0|p|p|s|u|sdw1|sdw1|40000|/data/primary0")
        m = Segment.initFromString("2|0|m|m|s|u|sdw2|sdw2|50000|/data/mirror0")
        self.seg_recovery_info = RecoveryInfo(m.getSegmentDataDirectory(),
                                              m.getSegmentPort(),
                                              m.getSegmentDbId(),
                                              p.getSegmentHostName(),
                                              p.getSegmentPort(),
                                              p.getSegmentDataDirectory(),
                                              False, True, '/tmp/test_progress_file')
        self.era = '1234_20211110'
        self.rsync_exclude_list = ['testfile.txt', 'pg_log']
        self.diff_recovery_cmd = gpsegrecovery.DifferentialRecovery(
            name='test differential recovery', recovery_info=self.seg_recovery_info,
            parallelRsyncDegree=1, logger=self.mock_logger, era=self.era)
        self.diff_recovery_cmd.rsync_exclude_list = self.rsync_exclude_list
        self.diff_recovery_cmd.progress_msg_suffix = "syncing"

    @patch('gppylib.db.catalog.RemoteQueryCommand.run', side_effect=Exception())
    def test_pg_start_backup_conn_exception(self, mock1):
        with self.assertRaises(Exception) as ex:
            self.diff_recovery_cmd.pg_start_backup()
        self.assertTrue('Failed to query pg_start_backup() for segment with host sdw1 and port 40000'
                        in str(ex.exception))

    @patch('gppylib.db.catalog.RemoteQueryCommand.__init__', return_value=None)
    @patch('gppylib.db.catalog.RemoteQueryCommand.run')
    def test_pg_start_backup_success(self, mock1, mock2):
        self.diff_recovery_cmd.pg_start_backup()
        self.assertEqual(1, self.mock_logger.debug.call_count)
        self.assertEqual([call('Successfully ran pg_start_backup for segment on host sdw1, port 40000')],
                         self.mock_logger.debug.call_args_list)

    @patch('gppylib.db.catalog.RemoteQueryCommand.run', side_effect=Exception())
    def test_pg_stop_backup_conn_exception(self, mock1):
        with self.assertRaises(Exception) as ex:
            self.diff_recovery_cmd.pg_stop_backup()
        self.assertTrue('Failed to query pg_stop_backup() for segment with host sdw1 and port 40000'
                        in str(ex.exception))

    @patch('gppylib.db.catalog.RemoteQueryCommand.__init__', return_value=None)
    @patch('gppylib.db.catalog.RemoteQueryCommand.run')
    def test_pg_stop_backup_success(self, mock1, mock2):
        self.diff_recovery_cmd.pg_stop_backup()
        self.assertEqual(1, self.mock_logger.debug.call_count)
        self.assertEqual([call('Successfully ran pg_stop_backup for segment on host sdw1, port 40000')],
                         self.mock_logger.debug.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.parallel_rsync')
    @patch('gppylib.db.catalog.RemoteQueryCommand.get_results',
           return_value=[['1111','/data/mytblspace1'], ['2222','/data/mytblspace2']])
    @patch('gpsegrecovery.get_remote_link_path',
           return_value='/data/mytblspace1/2')
    @patch('os.listdir')
    @patch('os.symlink')
    def test_sync_tablespaces_outside_data_dir(self, mock1,mock2,mock3,mock4, mock_parallel_rsync):
        self.diff_recovery_cmd.sync_tablespaces()
        self.assertEqual(2, mock_parallel_rsync.call_count)
        self.assertEqual(call('/data/mytblspace1/2/', '/data/mytblspace2/2'), mock_parallel_rsync.call_args)
        self.assertEqual([call('Syncing tablespaces of dbid 2 which are outside of data_dir')],
                         self.mock_logger.debug.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.parallel_rsync')
    @patch('gppylib.db.catalog.RemoteQueryCommand.get_results',
           return_value=[['1234','/data/primary0']])
    @patch('os.listdir')
    @patch('os.symlink')
    def test_sync_tablespaces_within_data_dir(self, mock, mock2,mock3, mock_parallel_rsync):
        self.diff_recovery_cmd.sync_tablespaces()
        self.assertEqual(0, mock_parallel_rsync.call_count)
        self.assertEqual([call('Syncing tablespaces of dbid 2 which are outside of data_dir')],
                         self.mock_logger.debug.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.parallel_rsync')
    @patch('gppylib.db.catalog.RemoteQueryCommand.get_results',
           return_value=[['1111','/data/primary0'], ['2222','/data/mytblspace1']])
    @patch('gpsegrecovery.get_remote_link_path',
           return_value='/data/mytblspace1/2')
    @patch('os.listdir')
    @patch('os.symlink')
    def test_sync_tablespaces_mix_data_dir(self, mock1, mock2, mock3,mock4, mock_parallel_rsync):
        self.diff_recovery_cmd.sync_tablespaces()
        self.assertEqual(1, mock_parallel_rsync.call_count)
        self.assertEqual(call('/data/mytblspace1/2/', '/data/mytblspace1/2'), mock_parallel_rsync.call_args)
        self.assertEqual([call('Syncing tablespaces of dbid 2 which are outside of data_dir')],
                         self.mock_logger.debug.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.parallel_rsync')
    def test_sync_xlog_and_control_file_success(self, mock_parallel_rsync):
        self.diff_recovery_cmd.sync_xlog_and_control_file()
        self.assertEqual(1, mock_parallel_rsync.call_count)
        self.assertEqual(call("/data/primary0/pg_xlog/","/data/mirror0/pg_xlog/"), mock_parallel_rsync.call_args)
        self.assertEqual([call('Syncing pg_xlog directory of dbid 2'),
                          call('Syncing pg_control file of dbid 2')],
                         self.mock_logger.debug.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.parallel_rsync')
    def test_sync_pg_data_success(self, mock_parallel_rsync):
        self.diff_recovery_cmd.sync_pg_data()
        self.assertEqual(1, mock_parallel_rsync.call_count)
        self.assertEqual(call("/data/primary0","/data/mirror0"), mock_parallel_rsync.call_args)
        self.assertEqual([call('Syncing pg_data of dbid 2')],
                         self.mock_logger.debug.call_args_list)

    @patch('gppylib.commands.base.Command.__init__', return_value=None)
    @patch('gppylib.commands.base.Command.run')
    @patch('gppylib.commands.base.Command.get_results')
    def test_get_paths_to_sync_remote_files_success(self, mock_get_results, mock_run, mock_init):
        # Setup mock results
        mock_result = Mock()
        mock_result.stdout = "/data/primary0/file1.txt\n/data/primary0/file2.txt\n/data/primary0/pg_log/logfile.txt"
        mock_get_results.return_value = mock_result

        result = self.diff_recovery_cmd.get_paths_to_sync('/data/primary0', remote=True, fetch_files=True)

        # Verify command setup
        mock_init.assert_called_once_with("Get list of paths on source", 'find /data/primary0 -type f',
                                          ctxt=REMOTE, remoteHost='sdw1')
        mock_run.assert_called_once_with(validateAfter=True)

        # Verify filtering worked (pg_log should be excluded)
        expected_result = ["/data/primary0/file1.txt", "/data/primary0/file2.txt"]
        self.assertEqual(expected_result, result)

        # Verify logger calls
        self.assertEqual([call('Getting paths to sync for dir /data/primary0')],
                         self.mock_logger.info.call_args_list)

    @patch('gppylib.commands.base.Command.__init__', return_value=None)
    @patch('gppylib.commands.base.Command.run')
    @patch('gppylib.commands.base.Command.get_results')
    def test_get_paths_to_sync_remote_directories_success(self, mock_get_results, mock_run, mock_init):
        # Setup mock results
        mock_result = Mock()
        mock_result.stdout = "/data/primary0/base\n/data/primary0/global\n/data/primary0/pg_xlog"
        mock_get_results.return_value = mock_result

        result = self.diff_recovery_cmd.get_paths_to_sync('/data/primary0', remote=True, fetch_files=False)

        # Verify command setup for directories
        mock_init.assert_called_once_with("Get list of paths on source", 'find /data/primary0 -type d',
                                          ctxt=REMOTE, remoteHost='sdw1')
        mock_run.assert_called_once_with(validateAfter=True)

        # Verify all directories returned (none filtered)
        expected_result = ["/data/primary0/base", "/data/primary0/global", "/data/primary0/pg_xlog"]
        self.assertEqual(expected_result, result)

    @patch('os.path.exists', return_value=True)
    @patch('gppylib.commands.base.Command.__init__', return_value=None)
    @patch('gppylib.commands.base.Command.run')
    @patch('gppylib.commands.base.Command.get_results')
    def test_get_paths_to_sync_local_files_success(self, mock_get_results, mock_run, mock_init,
                                                   mock_exists):
        # Setup mock results
        mock_result = Mock()
        mock_result.stdout = "/data/mirror0/file1.txt\n/data/mirror0/file2.txt"
        mock_get_results.return_value = mock_result

        result = self.diff_recovery_cmd.get_paths_to_sync('/data/mirror0', remote=False, fetch_files=True)

        # Verify path existence check
        mock_exists.assert_called_once_with('/data/mirror0')

        # Verify command setup for local execution
        mock_init.assert_called_once_with("Get list of paths on target", 'find /data/mirror0 -type f', ctxt=LOCAL, remoteHost=None)
        mock_run.assert_called_once_with(validateAfter=True)

        expected_result = ["/data/mirror0/file1.txt", "/data/mirror0/file2.txt"]
        self.assertEqual(expected_result, result)

    @patch('os.path.exists', return_value=False)
    def test_get_paths_to_sync_local_path_not_exists(self, mock_exists):
        result = self.diff_recovery_cmd.get_paths_to_sync('/nonexistent/path', remote=False, fetch_files=True)

        # Verify path existence check
        mock_exists.assert_called_once_with('/nonexistent/path')

        # Should return empty list and log debug message
        self.assertEqual([], result)
        self.assertEqual([call('Getting paths to sync for dir /nonexistent/path')],
                         self.mock_logger.info.call_args_list)
        self.assertEqual([call('path /nonexistent/path does not exist, skipping')],
                         self.mock_logger.debug.call_args_list)

    @patch('gppylib.commands.base.Command.__init__', return_value=None)
    @patch('gppylib.commands.base.Command.run', side_effect=Exception('Error'))
    def test_get_paths_to_sync_remote_execution_error(self, mock_run, mock_init):
        with self.assertRaises(Exception) as ex:
            self.diff_recovery_cmd.get_paths_to_sync('/data/primary0', remote=True, fetch_files=True)

        expected_error = "Failed to list paths in directory /data/primary0 on host sdw1: Error"
        self.assertTrue(expected_error in str(ex.exception))

        mock_init.assert_called_once()
        mock_run.assert_called_once_with(validateAfter=True)

    @patch('os.path.exists', return_value=True)
    @patch('gppylib.commands.base.Command.__init__', return_value=None)
    @patch('gppylib.commands.base.Command.run', side_effect=Exception("Local command failed"))
    def test_get_paths_to_sync_local_execution_error(self, mock_run, mock_init, mock_exists):
        with self.assertRaises(Exception) as context:
            self.diff_recovery_cmd.get_paths_to_sync('/data/mirror0', remote=False, fetch_files=True)

        expected_error = "Failed to list paths in directory /data/mirror0 on host localhost: Local command failed"
        self.assertTrue(expected_error in str(context.exception))

        mock_exists.assert_called_once_with('/data/mirror0')
        mock_init.assert_called_once()
        mock_run.assert_called_once_with(validateAfter=True)

    @patch('gppylib.commands.base.Command.__init__', return_value=None)
    @patch('gppylib.commands.base.Command.run')
    @patch('gppylib.commands.base.Command.get_results')
    def test_get_paths_to_sync_filtering_with_exclude_list(self, mock_get_results, mock_run,
                                                           mock_init):
        # Setup mock results with files that should be filtered
        mock_result = Mock()
        mock_result.stdout = "/data/primary0/file1.txt\n/data/primary0/pg_log/logfile.txt\n/data/primary0/pg_log/postmaster.pid\n/data/primary0/pg_log/internal.auto.conf"
        mock_get_results.return_value = mock_result

        result = self.diff_recovery_cmd.get_paths_to_sync('/data/primary0', remote=True, fetch_files=True)

        # Only file1.txt should remain after filtering
        expected_result = ["/data/primary0/file1.txt"]
        self.assertEqual(expected_result, result)

    @patch('gppylib.commands.base.Command.__init__', return_value=None)
    @patch('gppylib.commands.base.Command.run')
    @patch('gppylib.commands.base.Command.get_results')
    def test_get_paths_to_sync_empty_result(self, mock_get_results, mock_run, mock_init):
        # Setup mock results with empty output
        mock_result = Mock()
        mock_result.stdout = ""
        mock_get_results.return_value = mock_result

        result = self.diff_recovery_cmd.get_paths_to_sync('/data/primary0', remote=True, fetch_files=True)

        # Should return empty list
        self.assertEqual([], result)

        # Verify command was still executed
        mock_init.assert_called_once()
        mock_run.assert_called_once_with(validateAfter=True)

    @patch('gppylib.commands.base.Command.__init__', return_value=None)
    @patch('gppylib.commands.base.Command.run')
    @patch('gppylib.commands.base.Command.get_results')
    def test_get_paths_to_sync_whitespace_handling(self, mock_get_results, mock_run, mock_init):
        # Setup mock results with whitespace and newlines
        mock_result = Mock()
        mock_result.stdout = "  /data/primary0/file1.txt  \n\n  /data/primary0/file2.txt  \n  "
        mock_get_results.return_value = mock_result

        result = self.diff_recovery_cmd.get_paths_to_sync('/data/primary0', remote=True, fetch_files=True)

        # Should handle whitespace correctly
        expected_result = ["/data/primary0/file1.txt", "/data/primary0/file2.txt"]
        self.assertEqual(expected_result, result)

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    @patch('os.remove')
    def test_delete_paths_only_on_target_files_success(self, mock_remove, mock_isdir, mock_islink, mock_isfile):
        """Test successful deletion of regular files"""
        paths_to_delete = ['/path/to/file1.txt', '/path/to/file2.txt']

        # Mock file detection
        mock_isfile.return_value = True
        mock_islink.return_value = False
        mock_isdir.return_value = False

        self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify os.remove was called for each file
        self.assertEqual(2, mock_remove.call_count)
        mock_remove.assert_any_call('/path/to/file1.txt')
        mock_remove.assert_any_call('/path/to/file2.txt')

        # Verify debug log was called
        self.assertEqual(1, self.mock_logger.debug.call_count)
        expected_log_msg = "Successfully deleted {} files for dbid {}".format(paths_to_delete, 2)
        self.mock_logger.debug.assert_called_with(expected_log_msg)

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    @patch('os.remove')
    def test_delete_paths_only_on_target_symlinks_success(self, mock_remove, mock_isdir, mock_islink, mock_isfile):
        """Test successful deletion of symbolic links"""
        paths_to_delete = ['/path/to/symlink1', '/path/to/symlink2']

        # Mock symlink detection
        mock_isfile.return_value = False
        mock_islink.return_value = True
        mock_isdir.return_value = False

        self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify os.remove was called for each symlink
        self.assertEqual(2, mock_remove.call_count)
        mock_remove.assert_any_call('/path/to/symlink1')
        mock_remove.assert_any_call('/path/to/symlink2')

        # Verify debug log was called
        self.assertEqual(1, self.mock_logger.debug.call_count)

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    @patch('os.rmdir')
    def test_delete_paths_only_on_target_directories_success(self, mock_rmdir, mock_isdir, mock_islink, mock_isfile):
        """Test successful deletion of directories"""
        paths_to_delete = ['/path/to/dir1', '/path/to/dir2']

        # Mock directory detection
        mock_isfile.return_value = False
        mock_islink.return_value = False
        mock_isdir.return_value = True

        self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify os.rmdir was called for each directory
        self.assertEqual(2, mock_rmdir.call_count)
        mock_rmdir.assert_any_call('/path/to/dir1')
        mock_rmdir.assert_any_call('/path/to/dir2')

        # Verify debug log was called
        self.assertEqual(1, self.mock_logger.debug.call_count)

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    @patch('os.remove')
    @patch('os.rmdir')
    def test_delete_paths_only_on_target_mixed_types_success(self, mock_rmdir, mock_remove, mock_isdir, mock_islink,
                                                             mock_isfile):
        """Test successful deletion of mixed file types"""
        paths_to_delete = ['/path/to/file.txt', '/path/to/symlink', '/path/to/directory']

        def mock_isfile_side_effect(path):
            return path == '/path/to/file.txt'

        def mock_islink_side_effect(path):
            return path == '/path/to/symlink'

        def mock_isdir_side_effect(path):
            return path == '/path/to/directory'

        mock_isfile.side_effect = mock_isfile_side_effect
        mock_islink.side_effect = mock_islink_side_effect
        mock_isdir.side_effect = mock_isdir_side_effect

        self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify appropriate deletion methods were called
        mock_remove.assert_any_call('/path/to/file.txt')
        mock_remove.assert_any_call('/path/to/symlink')
        mock_rmdir.assert_called_once_with('/path/to/directory')

        # Verify debug log was called
        self.assertEqual(1, self.mock_logger.debug.call_count)

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    def test_delete_paths_only_on_target_nonexistent_path_warning(self, mock_isdir, mock_islink, mock_isfile):
        """Test warning for non-existent or unsupported path types"""
        paths_to_delete = ['/path/to/nonexistent']

        # Mock path detection - none return True
        mock_isfile.return_value = False
        mock_islink.return_value = False
        mock_isdir.return_value = False

        self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify warning was logged
        self.assertEqual(1, self.mock_logger.warning.call_count)
        self.mock_logger.warning.assert_called_with("Path does not exist or unsupported type: %s",
                                                    '/path/to/nonexistent')

        # Verify debug log was still called
        self.assertEqual(1, self.mock_logger.debug.call_count)

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    @patch('os.remove')
    def test_delete_paths_only_on_target_file_deletion_exception(self, mock_remove, mock_isdir, mock_islink,
                                                                 mock_isfile):
        """Test exception handling when file deletion fails"""
        paths_to_delete = ['/path/to/file.txt']

        # Mock file detection
        mock_isfile.return_value = True
        mock_islink.return_value = False
        mock_isdir.return_value = False

        # Mock os.remove to raise an exception
        mock_remove.side_effect = OSError("Permission denied")

        with self.assertRaises(Exception) as ex:
            self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify the exception message format
        self.assertTrue("Failed to delete" in str(ex.exception))
        self.assertTrue("/path/to/file.txt" in str(ex.exception))
        self.assertTrue("Permission denied" in str(ex.exception))

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    @patch('os.rmdir')
    def test_delete_paths_only_on_target_directory_deletion_exception(self, mock_rmdir, mock_isdir, mock_islink,
                                                                      mock_isfile):
        """Test exception handling when directory deletion fails"""
        paths_to_delete = ['/path/to/directory']

        # Mock directory detection
        mock_isfile.return_value = False
        mock_islink.return_value = False
        mock_isdir.return_value = True

        # Mock os.rmdir to raise an exception
        mock_rmdir.side_effect = OSError("Directory not empty")

        with self.assertRaises(Exception) as ex:
            self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify the exception message format
        self.assertTrue("Failed to delete" in str(ex.exception))
        self.assertTrue("/path/to/directory" in str(ex.exception))
        self.assertTrue("Directory not empty" in str(ex.exception))

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    def test_delete_paths_only_on_target_empty_list(self, mock_isdir, mock_islink, mock_isfile):
        """Test handling of empty paths list"""
        paths_to_delete = []

        self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify no file system operations were attempted
        self.assertEqual(0, mock_isfile.call_count)
        self.assertEqual(0, mock_islink.call_count)
        self.assertEqual(0, mock_isdir.call_count)

        # Verify debug log was still called with empty list
        self.assertEqual(1, self.mock_logger.debug.call_count)
        expected_log_msg = "Successfully deleted {} files for dbid {}".format([], 2)
        self.mock_logger.debug.assert_called_with(expected_log_msg)

    @patch('os.path.isfile')
    @patch('os.path.islink')
    @patch('os.path.isdir')
    @patch('os.remove')
    def test_delete_paths_only_on_target_partial_failure(self, mock_remove, mock_isdir, mock_islink, mock_isfile):
        """Test behavior when some deletions succeed and others fail"""
        paths_to_delete = ['/path/to/file1.txt', '/path/to/file2.txt']

        # Mock file detection
        mock_isfile.return_value = True
        mock_islink.return_value = False
        mock_isdir.return_value = False

        # Mock os.remove to succeed for first file, fail for second
        def mock_remove_side_effect(path):
            if path == '/path/to/file2.txt':
                raise OSError("Permission denied")

        mock_remove.side_effect = mock_remove_side_effect

        with self.assertRaises(Exception) as ex:
            self.diff_recovery_cmd.delete_paths_only_on_target(paths_to_delete)

        # Verify first file was attempted to be deleted
        mock_remove.assert_any_call('/path/to/file1.txt')

        # Verify exception is raised for the second file
        self.assertTrue("Failed to delete" in str(ex.exception))
        self.assertTrue("/path/to/file2.txt" in str(ex.exception))

    @patch('__builtin__.open', create=True)
    def test_update_processed_files_success_with_assigned_tasks(self, mock_open):
        """Test successful progress update when pool has assigned tasks"""
        # Setup mock pool
        mock_pool = Mock()
        mock_pool.completed = 50
        mock_pool.assigned = 100
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 1000
        self.diff_recovery_cmd.progress_msg_suffix = "Test progress message"

        # Setup mock file
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify file operations
        mock_open.assert_called_once_with('/tmp/test_progress_file', 'a')

        # Verify progress calculation (50/100 = 50%, 50% of 1000 = 500 files)
        expected_progress_msg = "50% (500 / 1000 files processed) : Test progress message\r\n"
        mock_file.write.assert_called_once_with(expected_progress_msg)

        # Verify return value (50 < 100, so should return False)
        self.assertFalse(result)

    @patch('__builtin__.open', create=True)
    def test_update_processed_files_success_all_completed(self, mock_open):
        """Test successful progress update when all tasks are completed"""
        # Setup mock pool with all tasks completed
        mock_pool = Mock()
        mock_pool.completed = 100
        mock_pool.assigned = 100
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 500
        self.diff_recovery_cmd.progress_msg_suffix = "Syncing complete"

        # Setup mock file
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify progress calculation (100/100 = 100%, 100% of 500 = 500 files)
        expected_progress_msg = "100% (500 / 500 files processed) : Syncing complete\r\n"
        mock_file.write.assert_called_once_with(expected_progress_msg)

        # Verify return value (100 >= 100, so should return True)
        self.assertTrue(result)

    @patch('__builtin__.open', create=True)
    def test_update_processed_files_no_assigned_tasks(self, mock_open):
        """Test progress update when pool has no assigned tasks"""
        # Setup mock pool with no assigned tasks
        mock_pool = Mock()
        mock_pool.completed = 0
        mock_pool.assigned = 0
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 100
        self.diff_recovery_cmd.progress_msg_suffix = "No tasks"

        # Setup mock file
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify file was opened but no progress calculation was done
        mock_open.assert_called_once_with('/tmp/test_progress_file', 'a')

        # When pool.assigned is 0, no progress message should be written
        mock_file.write.assert_not_called()

        # Verify return value (0 >= 0, so should return True)
        self.assertTrue(result)

    @patch('__builtin__.open', create=True)
    def test_update_processed_files_zero_total_files(self, mock_open):
        """Test progress update with zero total files to sync"""
        # Setup mock pool
        mock_pool = Mock()
        mock_pool.completed = 10
        mock_pool.assigned = 20
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 0
        self.diff_recovery_cmd.progress_msg_suffix = "Zero files"

        # Setup mock file
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify progress calculation (10/20 = 50%, 50% of 0 = 0 files)
        expected_progress_msg = "50% (0 / 0 files processed) : Zero files\r\n"
        mock_file.write.assert_called_once_with(expected_progress_msg)

        # Verify return value (10 < 20, so should return False)
        self.assertFalse(result)

    @patch('__builtin__.open', create=True)
    def test_update_processed_files_partial_progress(self, mock_open):
        """Test progress update with partial completion"""
        # Setup mock pool
        mock_pool = Mock()
        mock_pool.completed = 25
        mock_pool.assigned = 80
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 800
        self.diff_recovery_cmd.progress_msg_suffix = "Partial sync"

        # Setup mock file
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify progress calculation (25/80 = 31%, 31% of 800 = 248 files)
        expected_progress_msg = "31% (248 / 800 files processed) : Partial sync\r\n"
        mock_file.write.assert_called_once_with(expected_progress_msg)

        # Verify return value (25 < 80, so should return False)
        self.assertFalse(result)

    @patch('__builtin__.open', side_effect=IOError("File write error"))
    def test_update_processed_files_file_write_exception(self, mock_open):
        """Test exception handling when file write fails"""
        # Setup mock pool
        mock_pool = Mock()
        mock_pool.completed = 30
        mock_pool.assigned = 60
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 300
        self.diff_recovery_cmd.progress_msg_suffix = "File error test"

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify file open was attempted
        mock_open.assert_called_once_with('/tmp/test_progress_file', 'a')

        # Verify warning was logged
        self.assertEqual(1, self.mock_logger.warning.call_count)
        expected_warning = "Failed to update sync progress for dbid 2: File write error"
        self.mock_logger.warning.assert_called_with(expected_warning)

        # Verify return value is still calculated correctly (30 < 60, so should return False)
        self.assertFalse(result)

    @patch('__builtin__.open', create=True)
    def test_update_processed_files_file_write_internal_exception(self, mock_open):
        """Test exception handling when file write operation fails internally"""
        # Setup mock pool
        mock_pool = Mock()
        mock_pool.completed = 40
        mock_pool.assigned = 80
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 400
        self.diff_recovery_cmd.progress_msg_suffix = "Internal error test"

        # Setup mock file to raise exception on write
        mock_file = Mock()
        mock_file.write.side_effect = OSError("Disk full")
        mock_open.return_value.__enter__.return_value = mock_file

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify file operations
        mock_open.assert_called_once_with('/tmp/test_progress_file', 'a')
        mock_file.write.assert_called_once()

        # Verify warning was logged
        self.assertEqual(1, self.mock_logger.warning.call_count)
        expected_warning = "Failed to update sync progress for dbid 2: Disk full"
        self.mock_logger.warning.assert_called_with(expected_warning)

        # Verify return value (40 < 80, so should return False)
        self.assertFalse(result)

    def test_update_processed_files_no_pool_attribute(self):
        """Test behavior when pool attribute is not set"""
        # Remove pool attribute to simulate error condition
        if hasattr(self.diff_recovery_cmd, 'pool'):
            delattr(self.diff_recovery_cmd, 'pool')

        # This should raise an AttributeError, but the method should handle it gracefully
        with self.assertRaises(AttributeError):
            self.diff_recovery_cmd.update_processed_files()

    @patch('__builtin__.open', create=True)
    def test_update_processed_files_completed_exceeds_assigned(self, mock_open):
        """Test progress update when completed exceeds assigned (edge case)"""
        # Setup mock pool where completed > assigned (shouldn't happen normally)
        mock_pool = Mock()
        mock_pool.completed = 120
        mock_pool.assigned = 100
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 1000
        self.diff_recovery_cmd.progress_msg_suffix = "Over-completion test"

        # Setup mock file
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify progress calculation (120/100 = 120%, 120% of 1000 = 1200 files)
        expected_progress_msg = "120% (1200 / 1000 files processed) : Over-completion test\r\n"
        mock_file.write.assert_called_once_with(expected_progress_msg)

        # Verify return value (120 >= 100, so should return True)
        self.assertTrue(result)

    @patch('__builtin__.open', create=True)
    def test_update_processed_files_empty_progress_suffix(self, mock_open):
        """Test progress update with empty progress message suffix"""
        # Setup mock pool
        mock_pool = Mock()
        mock_pool.completed = 15
        mock_pool.assigned = 30
        self.diff_recovery_cmd.pool = mock_pool

        # Setup other attributes
        self.diff_recovery_cmd.total_files_to_sync = 150
        self.diff_recovery_cmd.progress_msg_suffix = ""

        # Setup mock file
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        result = self.diff_recovery_cmd.update_processed_files()

        # Verify progress calculation (15/30 = 50%, 50% of 150 = 75 files)
        expected_progress_msg = "50% (75 / 150 files processed) : \r\n"
        mock_file.write.assert_called_once_with(expected_progress_msg)

        # Verify return value (15 < 30, so should return False)
        self.assertFalse(result)

    @patch('gpsegrecovery.WorkerPool')
    @patch('gpsegrecovery.RsyncFileChunk')
    @patch('gpsegrecovery.chunk_files')
    @patch('gpsegrecovery.get_file_list_diff')
    @patch('math.ceil')
    def test_parallel_rsync_success_normal_case(self, mock_ceil, mock_get_file_list_diff, mock_chunk_files,
                                                mock_rsync_chunk, mock_worker_pool):
        """Test successful parallel rsync with normal file counts"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_worker_pool.return_value = mock_pool_instance

        # Mock file lists
        files_on_source = ['/src/dir/file1.txt', '/src/dir/file2.txt', '/src/dir/file3.txt', '/src/dir/file4.txt']
        files_on_target = ['/dest/dir/file1.txt', '/dest/dir/file3.txt']
        directories_on_source = ['/src/dir/dir1', '/src/dir/dir2']
        directories_on_target = ['/dest/dir/dir1']

        # Mock get_paths_to_sync method
        def mock_get_paths_side_effect(dir_name, remote=True, fetch_files=True):
            if dir_name == '/src/dir/' and remote and fetch_files:
                return files_on_source
            elif dir_name == '/dest/dir/' and not remote and fetch_files:
                return files_on_target
            elif dir_name == '/src/dir/' and remote and not fetch_files:
                return directories_on_source
            elif dir_name == '/dest/dir/' and not remote and not fetch_files:
                return directories_on_target
            return []

        self.diff_recovery_cmd.get_paths_to_sync = Mock(side_effect=mock_get_paths_side_effect)
        self.diff_recovery_cmd.delete_paths_only_on_target = Mock()
        self.diff_recovery_cmd.update_processed_files = Mock(side_effect=[False, False, True])

        mock_get_file_list_diff.side_effect = [
            (['/src/dir/file2.txt', '/src/dir/file4.txt'], ['/dest/dir/file5.txt']),
            ([], ['/dest/dir/dir2'])
        ]

        # Mock file chunking
        mock_ceil.return_value = 2
        file_chunks = [['/src/dir/file1.txt', '/src/dir/file2.txt'], ['/src/dir/file3.txt', '/src/dir/file4.txt']]
        mock_chunk_files.return_value = file_chunks

        # Setup parallelRsyncDegree
        self.diff_recovery_cmd.parallelRsyncDegree = 2

        # Execute the method
        self.diff_recovery_cmd.parallel_rsync('/src/dir/', '/dest/dir/')

        # Verify WorkerPool creation
        mock_worker_pool.assert_called_once_with(numWorkers=2, logger=self.mock_logger)

        # Verify file list retrieval
        self.assertEqual(4, self.diff_recovery_cmd.get_paths_to_sync.call_count)

        # Verify file difference calculation
        self.assertEqual(2, mock_get_file_list_diff.call_count)

        # Verify deletion of target-only files
        self.diff_recovery_cmd.delete_paths_only_on_target.assert_called_once_with(['/dest/dir/file5.txt', '/dest/dir/dir2'])

        # Verify total files calculation
        self.assertEqual(4, self.diff_recovery_cmd.total_files_to_sync)

        # Verify file chunking
        mock_ceil.assert_called_once_with(float(4) / 2)
        mock_chunk_files.assert_called_once_with(files_on_source, 2)

        # Verify RsyncFileChunk commands creation
        self.assertEqual(2, mock_rsync_chunk.call_count)

        # Verify pool operations
        self.assertEqual(2, mock_pool_instance.addCommand.call_count)
        self.assertEqual(3, self.diff_recovery_cmd.update_processed_files.call_count)
        mock_pool_instance.check_results.assert_called_once()
        mock_pool_instance.haltWork.assert_called_once()

        # Verify logging
        self.mock_logger.info.assert_called_with("Starting parallel rsync from '%s' to '%s'", '/src/dir/', '/dest/dir/')

    @patch('gpsegrecovery.WorkerPool')
    def test_parallel_rsync_no_files_to_sync(self, mock_worker_pool):
        """Test parallel rsync when no files need syncing"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_worker_pool.return_value = mock_pool_instance

        # Mock empty file lists
        self.diff_recovery_cmd.get_paths_to_sync = Mock(return_value=[])
        self.diff_recovery_cmd.delete_paths_only_on_target = Mock()
        self.diff_recovery_cmd.progress_msg_suffix = "Test progress"

        # Execute the method
        self.diff_recovery_cmd.parallel_rsync('/source/dir', '/dest/dir')

        # Verify early return when no files
        self.assertEqual(0, self.diff_recovery_cmd.total_files_to_sync)
        self.mock_logger.debug.assert_called_with(
            "No files to sync while Test progress for segment with dbid 2"
        )

        # Verify pool cleanup still happens
        mock_pool_instance.haltWork.assert_called_once()

    @patch('gpsegrecovery.WorkerPool')
    @patch('gpsegrecovery.RsyncFileChunk')
    @patch('gpsegrecovery.chunk_files')
    @patch('gpsegrecovery.get_file_list_diff')
    def test_parallel_rsync_small_file_count(self, mock_get_file_list_diff, mock_chunk_files, mock_rsync_chunk,
                                             mock_worker_pool):
        """Test parallel rsync when file count is less than parallelRsyncDegree"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_worker_pool.return_value = mock_pool_instance

        # Mock small file list
        files_on_source = ['/src/file1.txt']
        self.diff_recovery_cmd.get_paths_to_sync = Mock(side_effect=[files_on_source, [], [], []])
        self.diff_recovery_cmd.delete_paths_only_on_target = Mock()
        self.diff_recovery_cmd.update_processed_files = Mock(return_value=True)

        # Mock file differences (no differences)
        mock_get_file_list_diff.return_value = ([], [])

        # Mock file chunking
        file_chunks = [['/src/file1.txt']]
        mock_chunk_files.return_value = file_chunks

        # Setup parallelRsyncDegree larger than file count
        self.diff_recovery_cmd.parallelRsyncDegree = 4

        # Execute the method
        self.diff_recovery_cmd.parallel_rsync('/source/dir', '/dest/dir')

        # Verify files_per_process is set to 1 when total_files < parallelRsyncDegree
        self.assertEqual(1, self.diff_recovery_cmd.total_files_to_sync)
        mock_chunk_files.assert_called_once_with(files_on_source, 1)

    @patch('gpsegrecovery.WorkerPool')
    @patch('__builtin__.open', create=True)
    def test_parallel_rsync_get_paths_exception(self, mock_open, mock_worker_pool):
        """Test parallel rsync exception handling during path retrieval"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_worker_pool.return_value = mock_pool_instance

        # Mock exception in get_paths_to_sync
        self.diff_recovery_cmd.get_paths_to_sync = Mock(side_effect=Exception("Path retrieval failed"))

        # Setup mock file for exception logging
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        # Execute and verify exception
        with self.assertRaises(Exception) as context:
            self.diff_recovery_cmd.parallel_rsync('/source/dir', '/dest/dir')

        # Verify exception message format
        expected_msg = "Failed to sync /source/dir with /dest/dir for segment with dbid 2: error: Path retrieval failed"
        self.assertTrue(expected_msg in str(context.exception))

        # Verify exception was logged to progress file
        mock_open.assert_called_with('/tmp/test_progress_file', 'a')
        mock_file.write.assert_called_with(expected_msg + '\n')

        # Verify pool cleanup
        mock_pool_instance.haltWork.assert_called_once()

    @patch('gpsegrecovery.WorkerPool')
    @patch('gpsegrecovery.RsyncFileChunk')
    @patch('gppylib.utils.chunk_files')
    @patch('gppylib.utils.get_file_list_diff')
    @patch('__builtin__.open', create=True)
    def test_parallel_rsync_delete_paths_exception(self, mock_open, mock_get_file_list_diff, mock_chunk_files,
                                                   mock_rsync_chunk, mock_worker_pool):
        """Test parallel rsync exception handling during file deletion"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_worker_pool.return_value = mock_pool_instance

        # Mock file lists
        files_on_source = ['/src/file1.txt']
        self.diff_recovery_cmd.get_paths_to_sync = Mock(side_effect=[files_on_source, [], [], []])
        self.diff_recovery_cmd.delete_paths_only_on_target = Mock(side_effect=Exception("Delete failed"))

        # Mock file differences
        mock_get_file_list_diff.return_value = ([], ['/dest/unwanted.txt'])

        # Setup mock file for exception logging
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        # Execute and verify exception
        with self.assertRaises(Exception) as context:
            self.diff_recovery_cmd.parallel_rsync('/source/dir', '/dest/dir')

        # Verify exception propagation
        expected_msg = "Failed to sync /source/dir with /dest/dir for segment with dbid 2: error: Delete failed"
        self.assertTrue(expected_msg in str(context.exception))

        # Verify pool cleanup
        mock_pool_instance.haltWork.assert_called_once()

    @patch('gpsegrecovery.WorkerPool')
    @patch('gpsegrecovery.RsyncFileChunk')
    @patch('gppylib.utils.chunk_files')
    @patch('gppylib.utils.get_file_list_diff')
    @patch('__builtin__.open', create=True)
    def test_parallel_rsync_pool_check_results_exception(self, mock_open, mock_get_file_list_diff, mock_chunk_files,
                                                         mock_rsync_chunk, mock_worker_pool):
        """Test parallel rsync exception handling during pool result checking"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_pool_instance.check_results.side_effect = Exception("Pool check failed")
        mock_worker_pool.return_value = mock_pool_instance

        # Mock successful setup but failing pool check
        files_on_source = ['/src/file1.txt']
        self.diff_recovery_cmd.get_paths_to_sync = Mock(side_effect=[files_on_source, [], [], []])
        self.diff_recovery_cmd.delete_paths_only_on_target = Mock()
        self.diff_recovery_cmd.update_processed_files = Mock(return_value=True)

        # Mock file differences and chunking
        mock_get_file_list_diff.return_value = ([], [])
        mock_chunk_files.return_value = [['/src/file1.txt']]

        # Setup parallelRsyncDegree
        self.diff_recovery_cmd.parallelRsyncDegree = 2

        # Setup mock file for exception logging
        mock_file = Mock()
        mock_open.return_value.__enter__.return_value = mock_file

        # Execute and verify exception
        with self.assertRaises(Exception) as context:
            self.diff_recovery_cmd.parallel_rsync('/source/dir', '/dest/dir')

        # Verify exception message
        expected_msg = "Failed to sync /source/dir with /dest/dir for segment with dbid 2: error: Pool check failed"
        self.assertTrue(expected_msg in str(context.exception))

        # Verify pool cleanup still happens
        mock_pool_instance.haltWork.assert_called_once()

    @patch('gpsegrecovery.WorkerPool')
    @patch('gpsegrecovery.RsyncFileChunk')
    @patch('gppylib.utils.chunk_files')
    @patch('gppylib.utils.get_file_list_diff')
    def test_parallel_rsync_update_processed_files_loop(self, mock_get_file_list_diff, mock_chunk_files,
                                                        mock_rsync_chunk, mock_worker_pool):
        """Test parallel rsync progress monitoring loop"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_worker_pool.return_value = mock_pool_instance

        # Mock file lists
        files_on_source = ['/src/file1.txt', '/src/file2.txt']
        self.diff_recovery_cmd.get_paths_to_sync = Mock(side_effect=[files_on_source, [], [], []])
        self.diff_recovery_cmd.delete_paths_only_on_target = Mock()

        # Mock update_processed_files to simulate progress (False, False, True)
        self.diff_recovery_cmd.update_processed_files = Mock(side_effect=[False, False, True])

        # Mock file differences and chunking
        mock_get_file_list_diff.return_value = ([], [])
        mock_chunk_files.return_value = [['/src/file1.txt'], ['/src/file2.txt']]

        # Setup parallelRsyncDegree
        self.diff_recovery_cmd.parallelRsyncDegree = 2

        # Execute the method
        self.diff_recovery_cmd.parallel_rsync('/source/dir', '/dest/dir')

        # Verify update_processed_files was called multiple times
        self.assertEqual(3, self.diff_recovery_cmd.update_processed_files.call_count)

        # Verify pool.join was called with timeout
        self.assertEqual(2, mock_pool_instance.join.call_count)
        mock_pool_instance.join.assert_called_with(timeout=0.1)

    @patch('gpsegrecovery.WorkerPool')
    @patch('gpsegrecovery.RsyncFileChunk')
    @patch('gpsegrecovery.chunk_files')
    @patch('gpsegrecovery.get_file_list_diff')
    @patch('math.ceil')
    def test_parallel_rsync_custom_files_per_process(self, mock_ceil, mock_get_file_list_diff, mock_chunk_files,
                                                     mock_rsync_chunk, mock_worker_pool):
        """Test parallel rsync with custom files_per_process parameter"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_worker_pool.return_value = mock_pool_instance

        # Mock large file list
        files_on_source = ['/src/file{}.txt'.format(i) for i in range(1, 101)]  # 100 files
        self.diff_recovery_cmd.get_paths_to_sync = Mock(side_effect=[files_on_source, [], [], []])
        self.diff_recovery_cmd.delete_paths_only_on_target = Mock()
        self.diff_recovery_cmd.update_processed_files = Mock(return_value=True)

        # Mock file differences and chunking
        mock_get_file_list_diff.return_value = ([], [])

        # Setup parallelRsyncDegree
        self.diff_recovery_cmd.parallelRsyncDegree = 4

        # Mock ceil to return expected value
        mock_ceil.return_value = 25  # 100/4 = 25

        # Execute with custom files_per_process
        self.diff_recovery_cmd.parallel_rsync('/source/dir', '/dest/dir')

        # Verify ceil calculation was done correctly
        mock_ceil.assert_called_once_with(float(100) / 4)

        # Verify chunk_files was called with calculated files_per_process (25, not 50)
        mock_chunk_files.assert_called_once_with(files_on_source, 25)

    @patch('gpsegrecovery.WorkerPool')
    @patch('gpsegrecovery.RsyncFileChunk')
    @patch('gppylib.utils.chunk_files')
    @patch('gppylib.utils.get_file_list_diff')
    def test_parallel_rsync_rsync_chunk_creation(self, mock_get_file_list_diff, mock_chunk_files, mock_rsync_chunk,
                                                 mock_worker_pool):
        """Test parallel rsync RsyncFileChunk command creation"""
        # Setup mock dependencies
        mock_pool_instance = Mock()
        mock_worker_pool.return_value = mock_pool_instance

        # Mock file lists
        files_on_source = ['/src/file1.txt', '/src/file2.txt', '/src/file3.txt']
        self.diff_recovery_cmd.get_paths_to_sync = Mock(side_effect=[files_on_source, [], [], []])
        self.diff_recovery_cmd.delete_paths_only_on_target = Mock()
        self.diff_recovery_cmd.update_processed_files = Mock(return_value=True)

        # Mock file differences and chunking
        mock_get_file_list_diff.return_value = ([], [])
        chunk1 = ['/src/file1.txt', '/src/file2.txt']
        chunk2 = ['/src/file3.txt']
        mock_chunk_files.return_value = [chunk1, chunk2]

        # Setup parallelRsyncDegree
        self.diff_recovery_cmd.parallelRsyncDegree = 2

        # Execute the method
        self.diff_recovery_cmd.parallel_rsync('/source/dir', '/dest/dir')

        # Verify RsyncFileChunk creation
        self.assertEqual(2, mock_rsync_chunk.call_count)

        # Verify first chunk command
        first_call = mock_rsync_chunk.call_args_list[0]
        self.assertEqual(first_call[1]['name'], 'Syncing chunk 1 of 2')
        self.assertEqual(first_call[1]['file_chunk'], chunk1)
        self.assertEqual(first_call[1]['source_dir'], '/source/dir')
        self.assertEqual(first_call[1]['dest_dir'], '/dest/dir')
        self.assertEqual(first_call[1]['source_hostname'], 'sdw1')

        # Verify second chunk command
        second_call = mock_rsync_chunk.call_args_list[1]
        self.assertEqual(second_call[1]['name'], 'Syncing chunk 2 of 2')
        self.assertEqual(second_call[1]['file_chunk'], chunk2)

    def _create_rsync_file_chunk_mocks(self, mock_tempfile, mock_rsync_class, rsync_rc, rsync_stderr='', raise_error=False):
        """Helper method to setup mocks for RsyncFileChunk tests"""
        mock_temp = Mock()
        mock_temp.name = '/tmp/test_tempfile'
        mock_temp.__enter__ = Mock(return_value=mock_temp)
        mock_temp.__exit__ = Mock(return_value=False)
        mock_tempfile.return_value = mock_temp

        mock_rsync = Mock()
        mock_results = Mock(rc=rsync_rc, stderr=rsync_stderr, stdout='', completed=True, halt=False)
        mock_rsync.results = mock_results
        mock_rsync.get_results.return_value = mock_results
        if raise_error:
            mock_rsync.run.side_effect = ExecutionError("Connection refused", mock_rsync)
        mock_rsync_class.return_value = mock_rsync
        return mock_rsync

    @patch('gpsegrecovery.os.remove')
    @patch('gpsegrecovery.os.path.exists', return_value=True)
    @patch('gpsegrecovery.tempfile.NamedTemporaryFile')
    @patch('gpsegrecovery.Rsync')
    def test_rsync_file_chunk_success_returns_rc_zero(self, mock_rsync_class, mock_tempfile, mock_exists, mock_remove):
        """Test RsyncFileChunk with successful rsync maintains rc=0"""
        self._create_rsync_file_chunk_mocks(mock_tempfile, mock_rsync_class, rsync_rc=0)

        chunk = gpsegrecovery.RsyncFileChunk(
            name='test_chunk',
            file_chunk=['/data/file1.txt'],
            source_dir='/data',
            dest_dir='/mirror',
            source_hostname='sdw1'
        )
        chunk.run()

        self.assertEqual(chunk.results.rc, 0)

    @patch('gpsegrecovery.os.remove')
    @patch('gpsegrecovery.os.path.exists', return_value=True)
    @patch('gpsegrecovery.tempfile.NamedTemporaryFile')
    @patch('gpsegrecovery.Rsync')
    def test_rsync_file_chunk_code_23_normalized_to_zero(self, mock_rsync_class, mock_tempfile, mock_exists, mock_remove):
        """Test RsyncFileChunk with rc=23 (No such file) is normalized to rc=0"""
        self._create_rsync_file_chunk_mocks(
            mock_tempfile, mock_rsync_class, rsync_rc=23,
            rsync_stderr='rsync: link_stat "xlogtemp.3962" failed: No such file or directory (2)'
        )

        chunk = gpsegrecovery.RsyncFileChunk(
            name='test_chunk',
            file_chunk=['/data/file1.txt'],
            source_dir='/data',
            dest_dir='/mirror',
            source_hostname='sdw1'
        )
        chunk.run()

        self.assertEqual(chunk.results.rc, 0)

    @patch('gpsegrecovery.os.remove')
    @patch('gpsegrecovery.os.path.exists', return_value=True)
    @patch('gpsegrecovery.tempfile.NamedTemporaryFile')
    @patch('gpsegrecovery.Rsync')
    def test_rsync_file_chunk_code_24_normalized_to_zero(self, mock_rsync_class, mock_tempfile, mock_exists, mock_remove):
        """Test RsyncFileChunk with rc=24 (file has vanished) is normalized to rc=0"""
        self._create_rsync_file_chunk_mocks(
            mock_tempfile, mock_rsync_class, rsync_rc=24,
            rsync_stderr='rsync warning: some files vanished before they could be transferred (code 24)'
        )

        chunk = gpsegrecovery.RsyncFileChunk(
            name='test_chunk',
            file_chunk=['/data/file1.txt'],
            source_dir='/data',
            dest_dir='/mirror',
            source_hostname='sdw1'
        )
        chunk.run()

        self.assertEqual(chunk.results.rc, 0)

    @patch('gpsegrecovery.tempfile.NamedTemporaryFile')
    @patch('gpsegrecovery.Rsync')
    def test_rsync_file_chunk_other_error_codes_raise_exception(self, mock_rsync_class, mock_tempfile):
        """Test RsyncFileChunk with other error codes causes ExecutionError"""
        self._create_rsync_file_chunk_mocks(
            mock_tempfile, mock_rsync_class, rsync_rc=1,
            rsync_stderr='rsync: connection refused', raise_error=True
        )

        chunk = gpsegrecovery.RsyncFileChunk(
            name='test_chunk',
            file_chunk=['/data/file1.txt'],
            source_dir='/data',
            dest_dir='/mirror',
            source_hostname='sdw1'
        )

        with self.assertRaises(ExecutionError):
            chunk.run()

    def tearDown(self):
        super(DifferentialRecoveryClsTestCase, self).tearDown()


class DifferentialRecoveryRunTestCase(GpTestCase):
    def setUp(self):
        # TODO should we mock the set_recovery_cmd_results decorator and not worry about
        # testing the command results in this test class
        self.maxDiff = None
        self.mock_logger = Mock(spec=['log', 'info', 'debug', 'error', 'warn', 'exception'])
        self.apply_patches([
            patch('gpsegrecovery.DifferentialRecovery.sync_tablespaces', return_value = Mock()),
            patch('gpsegrecovery.DifferentialRecovery.pg_start_backup', return_value=Mock()),
            patch('gpsegrecovery.DifferentialRecovery.pg_stop_backup', return_value=Mock()),
            patch('gpsegrecovery.DifferentialRecovery.parallel_rsync', return_value=Mock()),
            patch('gpsegrecovery.ModifyConfSetting', return_value=Mock()),
            patch('gpsegrecovery.start_segment', return_value=Mock()),
            patch('gppylib.commands.pg.PgReplicationSlot.slot_exists', return_value=Mock()),
            patch('gppylib.commands.pg.PgReplicationSlot.drop_slot', return_value=Mock()),
            patch('gppylib.commands.pg.PgReplicationSlot.create_slot', return_value=Mock()),
            patch('gppylib.commands.pg.PgBaseBackup.__init__', return_value=None),
            patch('gppylib.commands.pg.PgBaseBackup.run'),
            patch('gppylib.db.dbconn.connect', autospec=True),
            patch('gppylib.db.dbconn.execSQL', return_value=FakeCursor(my_list=[[True]])),
        ])

        self.mock_pgbasebackup_modifyconfsetting = self.get_mock_from_apply_patch('ModifyConfSetting')
        self.mock_sync_tablespaces = self.get_mock_from_apply_patch('sync_tablespaces')
        self.mock_pg_start_backup = self.get_mock_from_apply_patch('pg_start_backup')
        self.mock_pg_stop_backup = self.get_mock_from_apply_patch('pg_stop_backup')
        self.mock_pgbasebackup_init = self.get_mock_from_apply_patch('__init__')
        self.mock_pgbasebackup_run = self.get_mock_from_apply_patch('run')
        self.mock_parallel_rsync = self.get_mock_from_apply_patch('parallel_rsync')

        p = Segment.initFromString("1|0|p|p|s|u|sdw1|sdw1|40000|/data/primary0")
        m = Segment.initFromString("2|0|m|m|s|u|sdw2|sdw2|50000|/data/mirror0")
        self.seg_recovery_info = RecoveryInfo(m.getSegmentDataDirectory(),
                                              m.getSegmentPort(),
                                              m.getSegmentDbId(),
                                              p.getSegmentHostName(),
                                              p.getSegmentPort(),
                                              p.getSegmentDataDirectory(),
                                              False, True, '/tmp/test_progress_file')
        self.era = '1234_20211110'
        self.diff_recovery_cmd = gpsegrecovery.DifferentialRecovery(
            name='test differential recovery', recovery_info=self.seg_recovery_info,
            parallelRsyncDegree=16, logger=self.mock_logger, era=self.era)

    def tearDown(self):
        super(DifferentialRecoveryRunTestCase, self).tearDown()

    def _assert_parallel_rsync_runs(self):
        self.assertEqual(1, self.mock_rsync_init.call_count)
        self.assertEqual(1, self.mock_rsync_run.call_count)
        self.assertEqual(2, self.mock_parallel_rsync.call_count)
        self.assertEqual(call(validateAfter=True), self.mock_rsync_run.call_args)
        expected_logger_info_args = [
            call('Running differential recovery with progress output temporarily in /tmp/test_progress_file'),
            call("Successfully ran differential recovery for dbid 2"),
            call("Updating /data/mirror0/postgresql.conf")]
        self.assertEqual(expected_logger_info_args, self.mock_logger.info.call_args_list)
        self.mock_pgbasebackup_modifyconfsetting.assert_called_once_with(
            'Updating %s/postgresql.conf' % self.seg_recovery_info.target_datadir,
            "{}/{}".format(self.seg_recovery_info.target_datadir, 'postgresql.conf'),
            'port', self.seg_recovery_info.target_port, optType='number')
        self.assertEqual(1, self.mock_pgbasebackup_modifyconfsetting.call_count)
        gpsegrecovery.start_segment.assert_called_once_with(self.seg_recovery_info, self.mock_logger, self.era)

    def _assert_basebackup_runs(self, expected_init_args):
        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual(expected_init_args, self.mock_pgbasebackup_init.call_args)
        self.assertEqual(1, self.mock_pgbasebackup_run.call_count)
        self.assertEqual(1, self.mock_pgbasebackup_modifyconfsetting.call_count)
        self.mock_pgbasebackup_modifyconfsetting.assert_called_once_with(
            'Updating %s/postgresql.conf' % self.seg_recovery_info.target_datadir,
            "{}/{}".format(self.seg_recovery_info.target_datadir, 'postgresql.conf'),
            'port', self.seg_recovery_info.target_port, optType='number')
        self.assertEqual(call(validateAfter=True), self.mock_pgbasebackup_run.call_args)
        expected_logger_info_args = [call('Running differential recovery with progress output temporarily in /tmp/test_progress_file'),
                                     call("Successfully ran differential recovery for dbid 2"),
                                     call("Updating /data/mirror0/postgresql.conf")]
        self.assertEqual(expected_logger_info_args, self.mock_logger.info.call_args_list)
        gpsegrecovery.start_segment.assert_called_once_with(self.seg_recovery_info, self.mock_logger, self.era)

    def _assert_cmd_passed(self):
        self.assertEqual(0, self.diff_recovery_cmd.get_results().rc)
        self.assertEqual('', self.diff_recovery_cmd.get_results().stdout)
        self.assertEqual('', self.diff_recovery_cmd.get_results().stderr)
        self.assertTrue(self.diff_recovery_cmd.get_results().wasSuccessful())

    def _assert_cmd_failed(self):
        self.assertEqual(1, self.diff_recovery_cmd.get_results().rc)
        self.assertEqual('', self.diff_recovery_cmd.get_results().stdout)
        self.assertEqual('', self.diff_recovery_cmd.get_results().stderr)
        self.assertFalse(self.diff_recovery_cmd.get_results().wasSuccessful())

    @patch('gpsegrecovery.DifferentialRecovery.write_conf_files', return_value=Mock())
    @patch('gppylib.commands.unix.Rsync.__init__', return_value=None)
    @patch('gppylib.commands.unix.Rsync.run')
    def test_rsync_run_passes(self, run, init, mock1):
        self.mock_rsync_run = run
        self.mock_rsync_init = init
        self.diff_recovery_cmd.run()
        self._assert_parallel_rsync_runs()
        self._assert_cmd_passed()

    @patch('gppylib.commands.unix.Rsync.__init__', return_value=None)
    @patch('gppylib.commands.unix.Rsync.run')
    def test_basebackup_run_passes(self, mock1, mock2):
        self.diff_recovery_cmd.run()
        expected_init_args = call("/data/mirror0", "sdw1", '40000', writeconffilesonly=True,
                                  replication_slot_name='internal_wal_replication_slot',
                                  target_gp_dbid=2, recovery_mode=False)
        self._assert_basebackup_runs(expected_init_args)
        self._assert_cmd_passed()

    @patch('gppylib.commands.pg.PgReplicationSlot.slot_exists', side_effect=Exception())
    def test_diff_recovery_slot_exists_exception(self, mock1):
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual([call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
                         self.mock_logger.info.call_args_list)

    @patch('gppylib.commands.pg.PgReplicationSlot.drop_slot', side_effect=Exception())
    def test_diff_recovery_drop_slot_exception(self, mock1):
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual([call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
                         self.mock_logger.info.call_args_list)

    def test_diff_recovery_pg_start_backup_exception(self):
        self.mock_pg_start_backup.side_effect = Exception()
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual([call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
                         self.mock_logger.info.call_args_list)

    @patch('gppylib.commands.pg.PgReplicationSlot.create_slot', side_effect=Exception())
    def test_diff_recovery_create_slot_exception(self, mock1):
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_pg_stop_backup.call_count)
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual([call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
                         self.mock_logger.info.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.sync_pg_data', side_effect=Exception())
    def test_diff_recovery_sync_pg_data_exception(self, mock1):
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_pg_stop_backup.call_count)
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual(
            [call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
            self.mock_logger.info.call_args_list)

    def test_diff_recovery_sync_tablespaces_exception(self):
        self.mock_sync_tablespaces.side_effect = Exception()
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_pg_stop_backup.call_count)
        self.assertEqual(1, self.mock_logger.debug.call_count)
        self.assertEqual([call('Syncing pg_data of dbid 2')],
                         self.mock_logger.debug.call_args_list)
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual(
            [call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
            self.mock_logger.info.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.sync_pg_data', return_value=Mock())
    def test_diff_recovery_pg_stop_backup_exception(self, mock1):
        self.mock_pg_stop_backup.side_effect = Exception()
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual(
            [call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
            self.mock_logger.info.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.sync_pg_data', return_value=Mock())
    @patch('gpsegrecovery.DifferentialRecovery.write_conf_files', side_effect=Exception())
    def test_diff_recovery_write_conf_files_exception(self, mock1, mock2):
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual(
            [call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
            self.mock_logger.info.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.sync_pg_data', return_value=Mock())
    @patch('gpsegrecovery.DifferentialRecovery.sync_xlog_and_control_file', side_effect=Exception())
    @patch('gpsegrecovery.DifferentialRecovery.write_conf_files', return_value=Mock())
    def test_diff_recovery_sync_xlog_and_control_file_exception(self, mock1, mock2,mock3):
        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_logger.info.call_count)
        self.assertEqual(
            [call('Running differential recovery with progress output temporarily in /tmp/test_progress_file')],
            self.mock_logger.info.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.sync_pg_data', return_value=Mock())
    @patch('gpsegrecovery.DifferentialRecovery.sync_xlog_and_control_file', return_value=Mock())
    def test_diff_recovery_modify_conf_setting_exception(self,mock1,mock2):
        self.mock_pgbasebackup_modifyconfsetting.side_effect = [Exception('modify conf port failed'), Mock()]
        self.diff_recovery_cmd.run()

        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual(1, self.mock_pgbasebackup_run.call_count)
        self.mock_pgbasebackup_modifyconfsetting.assert_called_once_with('Updating %s/postgresql.conf' % self.seg_recovery_info.target_datadir,
                                                                          "{}/{}".format(self.seg_recovery_info.target_datadir, 'postgresql.conf'),
                                                                          'port', self.seg_recovery_info.target_port, optType='number')
        self.assertEqual(1, self.mock_pgbasebackup_modifyconfsetting.call_count)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self.assertEqual(2, self.mock_logger.debug.call_count)
        self.assertEqual([call('Writing recovery.conf and internal.auto.conf files for dbid 2'),
                          call('Running pg_basebackup to only write configuration files')],
                         self.mock_logger.debug.call_args_list)
        self.assertEqual(3, self.mock_logger.info.call_count)
        self.assertEqual(
            [call('Running differential recovery with progress output temporarily in /tmp/test_progress_file'),
             call('Successfully ran differential recovery for dbid 2'),
             call('Updating /data/mirror0/postgresql.conf')],
            self.mock_logger.info.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.sync_pg_data', return_value=Mock())
    @patch('gpsegrecovery.DifferentialRecovery.sync_xlog_and_control_file', return_value=Mock())
    def test_diff_recovery_start_segment_exception(self,mock1,mock2):
        gpsegrecovery.start_segment.side_effect = [Exception('pg_ctl start failed'), Mock()]

        self.diff_recovery_cmd.run()
        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual(1, self.mock_pgbasebackup_run.call_count)
        gpsegrecovery.start_segment.assert_called_once_with(self.seg_recovery_info, self.mock_logger, self.era)

    @patch('gpsegrecovery.DifferentialRecovery.sync_pg_data', return_value=Mock())
    @patch('gpsegrecovery.DifferentialRecovery.sync_xlog_and_control_file', return_value=Mock())
    def test_diff_recovery_basebackup_run_one_exception(self,mock1,mock2):
        self.mock_pgbasebackup_run.side_effect = [Exception('backup failed once'), Mock()]

        self.diff_recovery_cmd.run()

        expected_init_args = call("/data/mirror0", "sdw1", '40000', writeconffilesonly=True,
                                  replication_slot_name='internal_wal_replication_slot',
                                  target_gp_dbid=2, recovery_mode=False)

        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual([expected_init_args], self.mock_pgbasebackup_init.call_args_list)
        self.assertEqual(1, self.mock_pgbasebackup_run.call_count)
        self.assertEqual([call(validateAfter=True)], self.mock_pgbasebackup_run.call_args_list)
        self.mock_logger.info.any_call('Running pg_basebackup failed: backup failed once')
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self.assertEqual(2, self.mock_logger.debug.call_count)
        self.assertEqual([call('Writing recovery.conf and internal.auto.conf files for dbid 2'),
                          call('Running pg_basebackup to only write configuration files')],
                         self.mock_logger.debug.call_args_list)

    @patch('gpsegrecovery.DifferentialRecovery.sync_pg_data', return_value=Mock())
    @patch('gpsegrecovery.DifferentialRecovery.sync_xlog_and_control_file', return_value=Mock())
    def test_diff_recovery_basebackup_init_exception(self,mock1,mock2):
        self.mock_pgbasebackup_init.side_effect = [Exception('backup init failed')]

        self.diff_recovery_cmd.run()
        expected_init_args = call("/data/mirror0", "sdw1", '40000', writeconffilesonly=True,
                                  replication_slot_name='internal_wal_replication_slot',
                                  target_gp_dbid=2, recovery_mode=False)
        self.assertEqual(1, self.mock_pgbasebackup_init.call_count)
        self.assertEqual(expected_init_args, self.mock_pgbasebackup_init.call_args)
        self.assertEqual(0, self.mock_pgbasebackup_run.call_count)
        self.assertEqual(0, gpsegrecovery.start_segment.call_count)
        self.assertEqual(0, self.mock_logger.exception.call_count)
        self.assertEqual(1, self.mock_logger.debug.call_count)
        self.assertEqual([call('Writing recovery.conf and internal.auto.conf files for dbid 2')],
                         self.mock_logger.debug.call_args_list)
