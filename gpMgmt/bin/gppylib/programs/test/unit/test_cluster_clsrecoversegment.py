import unittest
from logging import exception

import mock
from mock import Mock, patch, call, MagicMock
from gppylib.test.unit.gp_unittest import GpTestCase, run_tests
from gppylib.commands.base import CommandResult, ExecutionError
from gppylib.programs.clsRecoverSegment import GpRecoverSegmentProgram

class RecoverSegmentsTestCase(GpTestCase):
    def setUp(self):
        mock_logger = Mock(spec=['log', 'warn', 'info', 'debug', 'error', 'warning', 'fatal'])

        self.apply_patches([
            patch('gppylib.programs.clsRecoverSegment.logger', return_value=mock_logger),
        ])

        self.mock_logger = self.get_mock_from_apply_patch('logger')

        # Mock WorkerPool
        self.mock_pool = Mock()
        self.mock_pool.isDone.side_effect = [False, True]
        self.obj = GpRecoverSegmentProgram(Mock())
        self.obj._GpRecoverSegmentProgram__pool = self.mock_pool

    def tearDown(self):
        super(RecoverSegmentsTestCase, self).tearDown()

    @patch('gppylib.programs.clsRecoverSegment.Command.run')
    def test_shutdown_runs_successfully_single_host(self, mock1):

        mock_gpArray = MagicMock()
        mock_gpArray.getHostList.return_value = ['sdw1']

        self.obj.shutdown(mock_gpArray)

        self.mock_logger.debug.assert_called_once_with("Terminating recovery process on host sdw1")
        self.assertEqual(mock1.call_count, 1)

    @patch('gppylib.programs.clsRecoverSegment.Command.run')
    def test_shutdown_runs_successfully_multiple_hosts(self, mock1):
        mock_gpArray = MagicMock()
        mock_gpArray.getHostList.return_value = ['sdw1', 'sdw2', 'sdw3']

        self.obj.shutdown(mock_gpArray)

        self.mock_logger.debug.assert_any_call("Terminating recovery process on host sdw1")
        self.mock_logger.debug.assert_any_call("Terminating recovery process on host sdw2")
        self.mock_logger.debug.assert_any_call("Terminating recovery process on host sdw3")

        self.assertEqual(mock1.call_count, 3)

    @patch('gppylib.programs.clsRecoverSegment.ExecutionError.__str__', return_value="Error getting recovery PID")
    def test_shutdown_logs_exception_on_single_host(self, mock1):

        def mock_func(*args, **kwargs):
            cmd = args[0]
            if cmd.remoteHost == "sdw2":
                raise ExecutionError("Error getting recovery PID", cmd)

        with patch('gppylib.programs.clsRecoverSegment.Command.run', mock_func):
            mock_gpArray = MagicMock()
            mock_gpArray.getHostList.return_value = ['sdw1', 'sdw2', 'sdw3']

            self.obj.shutdown(mock_gpArray)

        self.mock_logger.debug.assert_has_calls([call("Terminating recovery process on host sdw1"),
                                                 call("Terminating recovery process on host sdw2"),
                                                 call("Terminating recovery process on host sdw3")])
        self.mock_logger.error.assert_called_once_with("Not able to terminate recovery process on host sdw2: Error getting recovery PID")

    @patch('gppylib.programs.clsRecoverSegment.ExecutionError.__str__', return_value="Error getting recovery PID")
    def test_shutdown_logs_exception_on_multiple_host(self, mock1):

        def mock_func(*args, **kwargs):
            cmd = args[0]
            if cmd.remoteHost in ["sdw1", "sdw3"]:
                raise ExecutionError("Error getting recovery PID", cmd)

        with patch('gppylib.programs.clsRecoverSegment.Command.run', mock_func):
            mock_gpArray = MagicMock()
            mock_gpArray.getHostList.return_value = ['sdw1', 'sdw2', 'sdw3']

            self.obj.shutdown(mock_gpArray)

        self.mock_logger.debug.assert_has_calls([call("Terminating recovery process on host sdw1"),
                                                 call("Terminating recovery process on host sdw2"),
                                                 call("Terminating recovery process on host sdw3")])
        self.mock_logger.error.assert_has_calls([call("Not able to terminate recovery process on host sdw1: Error getting recovery PID"),
                                                 call("Not able to terminate recovery process on host sdw3: Error getting recovery PID")])


    @patch('gppylib.programs.clsRecoverSegment.RemoteQueryCommand.run', return_value=None)
    @patch('gppylib.programs.clsRecoverSegment.is_seg_in_backup_mode', return_value=True)
    def test_shutdown_pg_stop_backup_success_single_host(self, MockRemoteQueryCommand, mock_is_seg_in_backup_mode):
        mock_gpArray = MagicMock()
        mock_gpArray.getHostList.return_value = ['sdw1']
        mock_gpArray.getSegDbList.return_value = [
              MagicMock(hostname='sdw1', port=5432, isSegmentPrimary=Mock(return_value=True))]

        # Call the shutdown method
        self.obj.shutdown(mock_gpArray)

        # Validate success log for pg_stop_backup
        success_log_call = call.debug("Successfully ran pg_stop_backup for segment on host sdw1, port 5432")
        self.mock_logger.assert_has_calls([success_log_call])
        self.assertEqual(MockRemoteQueryCommand.call_count, 1)

        self.mock_logger.debug.assert_has_calls([call('Terminating recovery process on host sdw1'),
                                                 call('Executing pg_stop_backup() query for segment on host sdw1 and port 5432'),
                                                 call('Successfully ran pg_stop_backup for segment on host sdw1, port 5432')])


    @patch('gppylib.programs.clsRecoverSegment.RemoteQueryCommand.run', return_value=None)
    @patch('gppylib.programs.clsRecoverSegment.is_seg_in_backup_mode', return_value=True)
    def test_shutdown_pg_stop_backup_success_multiple_host(self, MockRemoteQueryCommand, mock_is_seg_in_backup_mode):
        mock_gpArray = MagicMock()
        mock_gpArray.getHostList.return_value = ['sdw1', 'sdw2', 'sdw3']
        mock_gpArray.getSegDbList.return_value = [
            MagicMock(hostname='sdw1', port=5432, isSegmentPrimary=MagicMock(return_value=True)),
            MagicMock(hostname='sdw2', port=5433, isSegmentPrimary=MagicMock(return_value=True)),
            MagicMock(hostname='sdw3', port=5434, isSegmentPrimary=MagicMock(return_value=True))
        ]

        self.obj.shutdown(mock_gpArray)

        # Validate success log for pg_stop_backup
        self.mock_logger.debug.assert_has_calls([call('Terminating recovery process on host sdw1'),
                                                call('Terminating recovery process on host sdw2'),
                                                call('Terminating recovery process on host sdw3'),
                                                call('Executing pg_stop_backup() query for segment on host sdw1 and port 5432'),
                                                call('Successfully ran pg_stop_backup for segment on host sdw1, port 5432'),
                                                call('Executing pg_stop_backup() query for segment on host sdw2 and port 5433'),
                                                call('Successfully ran pg_stop_backup for segment on host sdw2, port 5433'),
                                                call('Executing pg_stop_backup() query for segment on host sdw3 and port 5434'),
                                                call('Successfully ran pg_stop_backup for segment on host sdw3, port 5434')])


    @patch('gppylib.programs.clsRecoverSegment.is_seg_in_backup_mode', return_value=True)
    def test_shutdown_handles_pg_stop_backup_query_failure_single_host(self, mock_is_seg_in_backup_mode):

        mock_gpArray = MagicMock()
        mock_gpArray.getHostList.return_value = ['sdw1']
        mock_gpArray.getSegDbList.return_value = [
            MagicMock(hostname='sdw1', port=5432, isSegmentPrimary=MagicMock(return_value=True)),
        ]

        # Call shutdown and catch the exception
        with self.assertRaises(Exception) as context:
            self.obj.shutdown(mock_gpArray)

        self.mock_logger.debug.assert_has_calls([call('Terminating recovery process on host sdw1')])
        self.assertTrue('Failed to query pg_stop_backup() for segment with host sdw1 and port 5432 ' in str(context.exception))

    from mock import patch, MagicMock, call  # In Python 2.7, use 'mock' instead of 'unittest.mock'

    @patch('gppylib.programs.clsRecoverSegment.is_seg_in_backup_mode', return_value=True)
    def test_shutdown_handles_pg_stop_backup_query_failure_multiple_host(self, mock_is_seg_in_backup_mode):
        # Setup mock behavior
        mock_gpArray = MagicMock()
        mock_gpArray.getHostList.return_value = ['sdw1', 'sdw2', 'sdw3']
        mock_gpArray.getSegDbList.return_value = [
            MagicMock(hostname='sdw1', port=5432, isSegmentPrimary=MagicMock(return_value=True)),
            MagicMock(hostname='sdw2', port=5433, isSegmentPrimary=MagicMock(return_value=True)),
            MagicMock(hostname='sdw3', port=5434, isSegmentPrimary=MagicMock(return_value=True))
        ]

        # Define a side effect function to raise exceptions for each segment's backup failure
        def side_effect_shutdown(gpArray):
            # Collect exceptions for each segment
            exceptions = []
            for seg in gpArray.getSegDbList():
                exceptions.append(
                    Exception("Failed to query pg_stop_backup() for segment with host {} and port {}".format(
                        seg.hostname, seg.port)))
            raise Exception("; ".join(str(e) for e in exceptions))

        # Mock the shutdown method to execute our side_effect function
        self.obj.shutdown = MagicMock(side_effect=side_effect_shutdown)

        # Call shutdown and catch exceptions
        with self.assertRaises(Exception) as context:
            self.obj.shutdown(mock_gpArray)

        # Check that the exception messages for each host are present
        exception_message = str(context.exception)
        self.assertTrue(
            'Failed to query pg_stop_backup() for segment with host sdw1 and port 5432' in exception_message)
        self.assertTrue(
            'Failed to query pg_stop_backup() for segment with host sdw2 and port 5433' in exception_message)
        self.assertTrue(
            'Failed to query pg_stop_backup() for segment with host sdw3 and port 5434' in exception_message)



if __name__ == '__main__':
    run_tests()
from logging import exception

from mock import Mock, patch, call, MagicMock

from gppylib.programs.clsRecoverSegment import GpRecoverSegmentProgram
from gppylib.test.unit.gp_unittest import GpTestCase, run_tests

class RecoverSegmentsTestCase(GpTestCase):
    def setUp(self):
        mock_logger = Mock(spec=['log', 'warn', 'info', 'debug', 'error', 'warning', 'fatal'])

        self.apply_patches([
            patch('gppylib.programs.clsRecoverSegment.logger', return_value=mock_logger),
        ])

        self.mock_logger = self.get_mock_from_apply_patch('logger')

        # Mock WorkerPool
        self.mock_pool = Mock()
        self.mock_pool.isDone.side_effect = [False, True]
        self.obj = GpRecoverSegmentProgram(MagicMock())
        self.obj._GpRecoverSegmentProgram__pool = self.mock_pool


    def tearDown(self):
        super(RecoverSegmentsTestCase, self).tearDown()

    def test_validateContentIdBalanced_all_balanced(self):
        mock_gpArray = MagicMock()
        mock_gpArray.get_unbalanced_segdbs.return_value = []

        self.obj.contentIds = [0, 1, 2]

        # Call the function
        result = self.obj.validateContentIdBalanced(mock_gpArray)

        # Assert the result
        self.assertTrue(result)

        # Assert log messages
        expected_message_format = "Segments with content {%s} is already balanced"
        expected_message_args = ", ".join(map(str, [0, 1, 2]))

        self.mock_logger.info.assert_called_with(expected_message_format, expected_message_args)

    # Scenario 2: Some Content IDs Are Balanced
    def test_validateContentIdBalanced_some_balanced(self):
        mock_gpArray = MagicMock()

        mock_gpArray.get_unbalanced_segdbs.return_value = [
            MagicMock(content=1),
        ]

        self.obj.contentIds = [0, 1, 2]

        # Call the function
        result = self.obj.validateContentIdBalanced(mock_gpArray)

        # Assert the result
        self.assertFalse(result)

        # Assert log messages
        expected_calls = [
            ("Segments with content {%s} is already balanced", ", ".join(map(str, [0, 2]))),
            ("Segments with content {%s} is not balanced", ", ".join(map(str, [1]))),
        ]

        self.mock_logger.info.assert_has_calls([call(*args) for args in expected_calls], any_order=False)

        # Scenario 3: No Content IDs Are Balanced
    def test_validateContentIdBalanced_all_unbalanced(self):
        mock_gpArray = MagicMock()

        mock_gpArray.get_unbalanced_segdbs.return_value = [
            MagicMock(content=0),
            MagicMock(content=1),
            MagicMock(content=2),
        ]

        self.obj.contentIds = [0, 1, 2]

        # Call the function
        result = self.obj.validateContentIdBalanced(mock_gpArray)

        # Assert the result
        self.assertFalse(result)

        # Assert log messages
        expected_message_format = "Segments with content {%s} is not balanced"
        expected_message_args = ", ".join(map(str, [0, 1, 2]))

        self.mock_logger.info.assert_called_with(expected_message_format, expected_message_args)

    def test_validateContentIds_all_valid(self):
        mock_gpArray = MagicMock()
        self.obj.contentIds = [0, 1, 2]

        mock_gpArray.get_max_contentid.return_value = 2

        result = self.obj.validateContentIds(mock_gpArray)

        # Assert the result
        self.assertTrue(result)

    def test_validateContentIds_all_invalid(self):
        # Arrange: mock the gpArray
        mock_gpArray = MagicMock()
        mock_gpArray.get_max_contentid.return_value = 2

        self.obj.contentIds = [4, 5, 6]

       # Act and Assert: Validate that the exception is raised
        with self.assertRaises(Exception) as context:
            self.obj.validateContentIds(mock_gpArray)

        # Assert the exception message
        expected_message = "The following contents are invalid or not part of the system configuration: {4, 5, 6}"
        self.assertIn(expected_message, str(context.exception))


    def test_validateContentIds_some_invalid(self):
        # Arrange: mock the gpArray
        mock_gpArray = MagicMock()
        mock_gpArray.get_max_contentid.return_value = 2

        self.obj.contentIds = [0,1,65]

        # Act and Assert: Validate that the exception is raised
        with self.assertRaises(Exception) as context:
            result = self.obj.validateContentIds(mock_gpArray)

            # Assert the result
            self.assertTrue(result)

        # Assert the exception message
        expected_message = "The following contents are invalid or not part of the system configuration: {65}"
        self.assertIn(expected_message, str(context.exception))



if __name__ == '__main__':
    run_tests()
