#!/usr/bin/env python
# -*- coding: utf-8 -*-
# Line too long - pylint: disable=C0301
#
# Copyright (c) Greenplum Inc 2008. All Rights Reserved. 
#

""" Unittesting for gplog module
"""
import os

from gppylib.gparray import GpArray, Segment, createSegmentRows, get_gparray_from_config
from gppylib import gplog
from gp_unittest import *
from io import BytesIO
from mock import patch, Mock
from gppylib.system.configurationInterface import GpConfigurationProvider

logger = gplog.get_unittest_logger()

class GpArrayTestCase(GpTestCase):
    # todo move to top
    def setUp(self):
        self.gpConfigMock = Mock()
        self.apply_patches([
            patch('os.environ', new={}),
            patch('gppylib.system.configurationImplGpdb.GpConfigurationProviderUsingGpdbCatalog', return_value=self.gpConfigMock),
        ])

    def test_spreadmirror_layout(self):
        """ Basic spread mirroring """
        mirror_type = 'spread'
        primary_portbase = 5000
        mirror_portbase = 6000
        interface_list = [1]
        dir_prefix = 'gpseg'

        hostlist = ['host1']
        primary_list = ['/db1']
        mirror_list = ['/mir1']
        
        #need to have enough hosts otherwise we get exceptions
        with self.assertRaises(Exception):
            createSegmentRows(hostlist, interface_list, primary_list, primary_portbase, mirror_type, 
                              mirror_list, mirror_portbase, dir_prefix)
        primary_list.append('/db2')
        mirror_list.append('/mir2')
        with self.assertRaises(Exception):
            createSegmentRows(hostlist, interface_list, primary_list, primary_portbase, mirror_type, 
                              mirror_list, mirror_portbase, dir_prefix)
        hostlist.append('host2')
        with self.assertRaises(Exception):
            createSegmentRows(hostlist, interface_list, primary_list, primary_portbase, mirror_type, 
                              mirror_list, mirror_portbase, dir_prefix)
        
        #now we have enough
        hostlist.append('host3')
        self._validate_array(self._setup_gparray(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                                                 mirror_list, mirror_portbase, dir_prefix))
        
        
        #enough
        hostlist = ['host1', 'host2', 'host3']
        primary_list = ['/db1', '/db2']
        mirror_list = ['/mir1', '/mir2']
        self._validate_array(self._setup_gparray(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                                                 mirror_list, mirror_portbase, dir_prefix))

        #typical thumper
        hostlist = ['sdw1', 'sdw2', 'sdw3', 'sdw4', 'sdw5']
        primary_list = ['/dbfast1', '/dbfast2', '/dbfast3', '/dbfast4']
        mirror_list = ['/dbfast1/mirror', '/dbfast2/mirror', '/dbfast3/mirror', '/dbfast4/mirror']
        self._validate_array(self._setup_gparray(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                                                 mirror_list, mirror_portbase, dir_prefix))

        #typical Thor
        hostlist = ['sdw1', 'sdw2', 'sdw3', 'sdw4', 'sdw5', 'sdw6', 'sdw7', 'sdw8', 'sdw9']
        primary_list = ['/dbfast1', '/dbfast2', '/dbfast3', '/dbfast4', '/dbfast5', '/dbfast6', '/dbfast7', '/dbfast8']
        mirror_list = ['/dbfast1/mirror', '/dbfast2/mirror', '/dbfast3/mirror', '/dbfast4/mirror',
                       '/dbfast5/mirror', '/dbfast6/mirror', '/dbfast7/mirror', '/dbfast8/mirror']
        self._validate_array(self._setup_gparray(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                                                 mirror_list, mirror_portbase, dir_prefix))


    def test_groupmirror_layout(self):
        """ Basic group mirroring """
        mirror_type = 'grouped'
        primary_portbase = 5000
        mirror_portbase = 6000
        interface_list = [1]
        dir_prefix = 'gpseg'

        hostlist = ['host1']
        primary_list = ['/db1']
        mirror_list = ['/mir1']
        
        #not enough
        with self.assertRaises(Exception):
            createSegmentRows(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                              mirror_list, mirror_portbase, dir_prefix)

        primary_list.append('/db2')
        mirror_list.append('/mir2')
        with self.assertRaises(Exception):
            createSegmentRows(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                              mirror_list, mirror_portbase, dir_prefix)
        
        #enough
        hostlist = ['host1', 'host2']
        primary_list = ['/db1', '/db2']
        mirror_list = ['/mir1', '/mir2']
        
         #typical thumper
        hostlist = ['sdw1', 'sdw2', 'sdw3', 'sdw4', 'sdw5']
        primary_list = ['/dbfast1', '/dbfast2', '/dbfast3', '/dbfast4']
        mirror_list = ['/dbfast1/mirror', '/dbfast2/mirror', '/dbfast3/mirror', '/dbfast4/mirror']
        self._validate_array(self._setup_gparray(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                                                 mirror_list, mirror_portbase, dir_prefix))

        #typical Thor
        hostlist = ['sdw1', 'sdw2', 'sdw3', 'sdw4', 'sdw5', 'sdw6', 'sdw7', 'sdw8', 'sdw9']
        primary_list = ['/dbfast1', '/dbfast2', '/dbfast3', '/dbfast4', '/dbfast5', '/dbfast6', '/dbfast7', '/dbfast8']
        mirror_list = ['/dbfast1/mirror', '/dbfast2/mirror', '/dbfast3/mirror', '/dbfast4/mirror',
                       '/dbfast5/mirror', '/dbfast6/mirror', '/dbfast7/mirror', '/dbfast8/mirror']
        self._validate_array(self._setup_gparray(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                                                 mirror_list, mirror_portbase, dir_prefix))


    def test_get_segment_list(self):
        mirror_type = 'grouped'
        primary_portbase = 5000
        mirror_portbase = 6000
        interface_list = [1]
        dir_prefix = 'gpseg'

        hostlist = ['sdw1', 'sdw2', 'sdw3', 'sdw4', 'sdw5']
        primary_list = ['/dbfast1', '/dbfast2', '/dbfast3', '/dbfast4']
        mirror_list = ['/dbfast1/mirror', '/dbfast2/mirror', '/dbfast3/mirror', '/dbfast4/mirror']

        gparray = self._setup_gparray(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                                      mirror_list, mirror_portbase, dir_prefix)
        self._validate_array(gparray)

        # test without expansion segments
        expansion_hosts = []
        self._validate_get_segment_list(gparray, hostlist, expansion_hosts, primary_list)

        # test with expansion segments
        expansion_hosts = ['sdw6', 'sdw7']
        rows =  createSegmentRows(expansion_hosts, interface_list, primary_list, primary_portbase, mirror_type,
                                  mirror_list, mirror_portbase, dir_prefix)
        offset = len(hostlist) * len(primary_list) # need to continue numbering where the last createSegmentRows left off
        for row in rows:
            gparray.addExpansionSeg(row.content+offset, 'p' if convert_bool(row.isprimary) else 'm', row.dbid+offset,
                                    'p' if convert_bool(row.isprimary) else 'm', row.host, row.address, row.port, row.fulldir)
        self._validate_get_segment_list(gparray, hostlist, expansion_hosts, primary_list)


    @patch('gppylib.system.configurationInterface.getConfigurationProvider')
    @patch('gppylib.system.environment.GpMasterEnvironment', return_value=Mock(), autospec=True)
    def test_get_gparray_from_config(self, gpMasterEnvironmentMock, getConfigProviderFunctionMock):
        os.environ['MASTER_DATA_DIRECTORY'] = "MY_TEST_DIR"
        configProviderMock = Mock(spec=GpConfigurationProvider)
        getConfigProviderFunctionMock.return_value = configProviderMock
        configProviderMock.initializeProvider.return_value = configProviderMock
        gpArrayMock = Mock(spec=GpArray)
        gpArrayMock.hasMirrors = False
        configProviderMock.loadSystemConfig.return_value = gpArrayMock
        gpMasterEnvironmentMock.return_value.getMasterPort.return_value = 123456

        gpArray = get_gparray_from_config()

        self.assertEquals(gpArray.hasMirrors, False)
        gpMasterEnvironmentMock.assert_called_once_with("MY_TEST_DIR", False)
        getConfigProviderFunctionMock.assert_any_call()
        configProviderMock.initializeProvider.assert_called_once_with(123456)
        configProviderMock.loadSystemConfig.assert_called_once_with(useUtilityMode=True)


#------------------------------- non-test helpers --------------------------------
    def _setup_gparray(self, hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                       mirror_list, mirror_portbase, dir_prefix):
        master = Segment(content = -1,
                    preferred_role = 'p',
                    dbid = 0,
                    role = 'p',
                    mode = 's',
                    status = 'u',
                    hostname = 'masterhost',
                    address = 'masterhost-1',
                    port = 5432,
                    datadir = '/masterdir')
        allrows = []
        allrows.append(master)
        rows =  createSegmentRows(hostlist, interface_list, primary_list, primary_portbase, mirror_type,
                                  mirror_list, mirror_portbase, dir_prefix)
        
        
        for row in rows:
            newrow = Segment(content = row.content,
                          preferred_role = 'p' if convert_bool(row.isprimary) else 'm',
                          dbid = row.dbid,
                          role = 'p' if convert_bool(row.isprimary) else 'm',
                          mode = 's',
                          status = 'u',
                          hostname = row.host,
                          address = row.address,
                          port = row.port,
                          datadir = row.fulldir)
            allrows.append(newrow)
        
        gparray = GpArray(allrows)
        return gparray
        
    def _validate_array(self, gparray): 
        portdict = {}
        lastport = 0
        for seg in gparray.segmentPairs:
            prim = seg.primaryDB            
            mir = seg.mirrorDB
            self.assertNotEqual(prim.hostname, mir.hostname)
            if prim.port not in portdict:
                portdict[prim.port] = 1
            else:
                portdict[prim.port] = 1 + portdict[prim.port]
            lastport = prim.port
            
        expected_count = portdict[lastport]
            
        for count in portdict.values():
            self.assertEquals(expected_count, count)

    def _validate_get_segment_list(self, gparray, hostlist, expansion_hosts, primary_list):
        hostlist.extend(expansion_hosts)
        expected = []
        for host in hostlist:
            for primary in primary_list:
                expected.append("host %s, primary %s" % (host, primary))

        has_expansion_hosts = (len(expansion_hosts) > 0)
        segments = gparray.getSegmentList(has_expansion_hosts)
        actual = []
        for segment in segments:
            primary = segment.primaryDB
            datadir = primary.datadir[0:primary.datadir.rindex("/")] # strip off the "/gpseg##" portion of the primary name for comparison
            actual.append("host %s, primary %s" % (primary.hostname, datadir))
        self.assertEquals(len(expected), len(actual))

        expected = sorted(expected)
        actual = sorted(actual)
        for i in range(len(expected)):
            self.assertEquals(expected[i], actual[i])

    @patch('gppylib.db.dbconn.execSQL', return_value=[['PostgreSQL 8.3.23 (Greenplum Database 5.0.0 build dev) on x86_64-pc-linux-gnu, compiled by GCC gcc (GCC) 4.4.7 20120313 (Red Hat 4.4.7-17) compiled on Feb  9 2017 23:06:31']])
    @patch('gppylib.db.dbconn.connect', autospec=True)
    def test_initFromCatalog_mismatched_versions(self, mock_connect, mock_execSQL):
        with self.assertRaisesRegexp(Exception, 'Cannot connect to GPDB version 5 from installed version 6'):
            GpArray.initFromCatalog(None)

    def test_get_min_primary_port_when_cluster_balanced(self):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        expected = 6000
        actual = GpArray.get_min_primary_port(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_min_primary_port_when_cluster_not_balanced(self):
        self.gpArray = self._createUnBalancedGpArrayWith2Primary2Mirrors()
        expected = 6000
        actual = GpArray.get_min_primary_port(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_max_primary_port_when_cluster_balanced(self):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        expected = 6001
        actual = GpArray.get_max_primary_port(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_max_primary_port_when_cluster_not_balanced(self):
        self.gpArray = self._createUnBalancedGpArrayWith2Primary2Mirrors()
        expected = 6001
        actual = GpArray.get_max_primary_port(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_min_mirror_port_when_cluster_balanced(self):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        expected = 7000
        actual = GpArray.get_min_mirror_port(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_min_mirror_port_when_cluster_not_balanced(self):
        self.gpArray = self._createUnBalancedGpArrayWith2Primary2Mirrors()
        expected = 7000
        actual = GpArray.get_min_mirror_port(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_max_mirror_port_when_cluster_balanced(self):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        expected = 7001
        actual = GpArray.get_max_mirror_port(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_max_mirror_port_when_cluster_not_balanced(self):
        self.gpArray = self._createUnBalancedGpArrayWith2Primary2Mirrors()
        expected = 7001
        actual = GpArray.get_max_mirror_port(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_primary_port_list_when_cluster_balanced(self):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        expected = [6000, 6001]
        actual = GpArray.get_primary_port_list(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_primary_port_list_when_cluster_not_balanced(self):
        self.gpArray = self._createUnBalancedGpArrayWith2Primary2Mirrors()
        expected = [6000, 6001]
        actual = GpArray.get_primary_port_list(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_primary_port_list_len_exception(self):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        self.gpArray.segmentPairs = []
        with self.assertRaisesRegexp(Exception, 'No primary ports found in array.'):
            GpArray.get_primary_port_list(self.gpArray)

    def test_get_mirror_port_list_when_cluster_balanced(self):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        expected = [7000, 7001]
        actual = GpArray.get_mirror_port_list(self.gpArray)
        self.assertEqual(expected, actual)

    def test_get_mirror_port_list_when_cluster_not_balanced(self):
        self.gpArray = self._createUnBalancedGpArrayWith2Primary2Mirrors()
        expected = [7000, 7001]
        actual = GpArray.get_mirror_port_list(self.gpArray)
        self.assertEqual(expected, actual)

    @patch('gppylib.gparray.GpArray.get_mirroring_enabled', return_value=False)
    def test_get_mirror_port_list_no_mirror_exception(self,mock1):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        with self.assertRaisesRegexp(Exception, 'Mirroring is not enabled'):
            GpArray.get_mirror_port_list(self.gpArray)

    @patch('gppylib.gparray.GpArray.get_mirroring_enabled', return_value=True)
    def test_get_mirror_port_list_len_exception(self, mock1):
        self.gpArray = self._createBalancedGpArrayWith2Primary2Mirrors()
        self.gpArray.segmentPairs = []
        with self.assertRaisesRegexp(Exception, 'No mirror ports found in array.'):
            GpArray.get_mirror_port_list(self.gpArray)

    def test_initFromGpSegmentString(self):
        expected = Segment(content = -1,
                    preferred_role = 'p',
                    dbid = 1,
                    role = 'p',
                    mode = 's',
                    status = 'u',
                    hostname = 'cdw',
                    address = 'cdw',
                    port = 6432,
                    datadir = '/data/master')

        # Positive test case
        result = Segment.initFromGpSegmentString("1 -1 p p s u 6432 cdw cdw /data/master")
        self.assertEqual(expected, result)

        # Negative test case to test invalid format
        with self.assertRaises(Exception) as e:
            result = Segment.initFromGpSegmentString("-1 p p s u 6432 cdw cdw /data/master")
            self.assertEqual("Expected 10 entries, but found: -1 p p s u 6432 cdw cdw /data/master", str(e.exception))

    def test_initFromGpSegmentFile(self):
        expected = self._createBalancedGpArrayWith2Primary2Mirrors()
        file_contents = "1 -1 p p s u 6432 cdw cdw /data/coordinator\n\
        2 0 p p s u 6000 sdw1 sdw1 /data/primary0\n\
        3 1 p p s u 6001 sdw2 sdw2 /data/primary1\n\
        4 0 m m s u 7000 sdw2 sdw2 /data/mirror0\n\
        5 1 m m s u 7001 sdw1 sdw1 /data/mirror1\n\
        6 -1 m m s u 6432 sdw3 sdw3 /data/standby"

        # Positive test case
        with patch("__builtin__.open", return_value=BytesIO(file_contents)), patch("os.path.exists") as mock_exists:
            mock_exists.return_value = True
            result = GpArray.initFromGpSegmentFile("gp_segment_configuration_file")
        self.assertEqual(str(expected), str(result))

        # Negative test case to test invalid format in the file
        file_contents = "-1 p p s u 6432 cdw cdw /data/coordinator"
        with patch("__builtin__.open", return_value=BytesIO(file_contents)), patch("os.path.exists") as mock_exists, self.assertRaises(Exception) as e:
            mock_exists.return_value = True
            result = GpArray.initFromGpSegmentFile("gp_segment_configuration_file")
        self.assertEquals("Invalid format in file 'gp_segment_configuration_file' specified in the 'gp_segment_configuration_file' guc. Expected 10 entries, but found: -1 p p s u 6432 cdw cdw /data/coordinator", str(e.exception))

        # Negative test case to error out when file doesn't exist
        with patch("__builtin__.open", return_value=BytesIO(file_contents)), self.assertRaises(Exception) as e:
            result = GpArray.initFromGpSegmentFile("gp_segment_configuration_file")
        self.assertEquals("Unable to find file 'gp_segment_configuration_file' specified in the 'gp_segment_configuration_file' guc", str(e.exception))


    def _createBalancedGpArrayWith2Primary2Mirrors(self):
        self.coordinator = Segment.initFromString(
            "1|-1|p|p|s|u|cdw|cdw|6432|/data/coordinator")
        self.primary0 = Segment.initFromString(
            "2|0|p|p|s|u|sdw1|sdw1|6000|/data/primary0")
        self.primary1 = Segment.initFromString(
            "3|1|p|p|s|u|sdw2|sdw2|6001|/data/primary1")
        self.mirror0 = Segment.initFromString(
            "4|0|m|m|s|u|sdw2|sdw2|7000|/data/mirror0")
        self.mirror1 = Segment.initFromString(
            "5|1|m|m|s|u|sdw1|sdw1|7001|/data/mirror1")
        self.standby = Segment.initFromString(
            "6|-1|m|m|s|u|sdw3|sdw3|6432|/data/standby")
        return GpArray([self.coordinator, self.standby, self.primary0, self.primary1, self.mirror0, self.mirror1])

    def _createUnBalancedGpArrayWith2Primary2Mirrors(self):
        self.coordinator = Segment.initFromString(
            "1|-1|p|p|s|u|cdw|cdw|6432|/data/coordinator")
        self.primary0 = Segment.initFromString(
            "2|0|m|p|s|u|sdw1|sdw1|6000|/data/primary0")
        self.primary1 = Segment.initFromString(
            "3|1|m|p|s|u|sdw2|sdw2|6001|/data/primary1")
        self.mirror0 = Segment.initFromString(
            "4|0|p|m|s|u|sdw2|sdw2|7000|/data/mirror0")
        self.mirror1 = Segment.initFromString(
            "5|1|p|m|s|u|sdw1|sdw1|7001|/data/mirror1")
        self.standby = Segment.initFromString(
            "6|-1|m|m|s|u|sdw3|sdw3|6432|/data/standby")
        return GpArray([self.coordinator, self.standby, self.primary0, self.primary1, self.mirror0, self.mirror1])

def convert_bool(val):
    if val == 't':
        return True
    else:
        return False

class SegmentIsReachableOnAddressTestCase(GpTestCase):
    """
    Test cases for Segment.isReachableOnAddress() method
    """

    def setUp(self):
        # Import real socket to get exception classes
        import socket as real_socket

        self.apply_patches([
            patch('gppylib.gparray.socket'),
            patch('gppylib.gparray.logger'),
        ])
        self.mock_socket = self.get_mock_from_apply_patch('socket')
        self.mock_logger = self.get_mock_from_apply_patch('logger')

        # Set real exception classes on the mock socket module
        self.mock_socket.gaierror = real_socket.gaierror
        self.mock_socket.herror = real_socket.herror
        self.mock_socket.timeout = real_socket.timeout
        self.mock_socket.error = real_socket.error

        # Create a test segment
        self.segment = Segment(
            content=0,
            preferred_role='m',
            dbid=2,
            role='m',
            mode='s',
            status='u',
            hostname='sdw1',
            address='sdw1-1',
            port=6000,
            datadir='/data/mirror0'
        )

    def test_successful_connection(self):
        """Test successful connection to mirror address and port"""
        # Mock successful socket connection
        mock_sock_instance = Mock()
        self.mock_socket.create_connection.return_value = mock_sock_instance

        # Test
        result = self.segment.isReachableOnAddress(timeout=5)

        # Verify
        self.assertTrue(result)
        self.mock_socket.create_connection.assert_called_once_with(('sdw1-1', 6000), timeout=5)
        mock_sock_instance.close.assert_called_once()
        self.mock_logger.debug.assert_called_once()

    def test_connection_refused(self):
        """Test connection refused (port not listening)"""
        # Mock connection refused
        import errno
        self.mock_socket.create_connection.side_effect = self.mock_socket.error(errno.ECONNREFUSED, 'Connection refused')

        # Test
        result = self.segment.isReachableOnAddress(timeout=5)

        # Verify
        self.assertFalse(result)
        self.mock_logger.warning.assert_called_once()
        self.assertIn('Failed to connect', str(self.mock_logger.warning.call_args))

    def test_network_unreachable(self):
        """Test network unreachable (ethernet cable down)"""
        # Mock network unreachable
        import errno
        self.mock_socket.create_connection.side_effect = OSError(errno.ENETUNREACH, 'Network is unreachable')

        # Test
        result = self.segment.isReachableOnAddress(timeout=5)

        # Verify
        self.assertFalse(result)
        self.mock_logger.warning.assert_called_once()
        self.assertIn('Failed to connect', str(self.mock_logger.warning.call_args))

    def test_dns_resolution_failure(self):
        """Test DNS resolution failure"""
        # Mock DNS resolution failure
        self.mock_socket.create_connection.side_effect = self.mock_socket.gaierror('Name or service not known')

        # Test
        result = self.segment.isReachableOnAddress(timeout=5)

        # Verify
        self.assertFalse(result)
        self.mock_logger.warning.assert_called_once()
        self.assertIn('Failed to resolve address', str(self.mock_logger.warning.call_args))

    def test_connection_timeout(self):
        """Test connection timeout"""
        # Mock connection timeout
        self.mock_socket.create_connection.side_effect = self.mock_socket.timeout('Connection timed out')

        # Test
        result = self.segment.isReachableOnAddress(timeout=2)

        # Verify
        self.assertFalse(result)
        self.mock_logger.warning.assert_called_once()
        self.assertIn('Connection timeout', str(self.mock_logger.warning.call_args))

    def test_os_error_network_error(self):
        """Test OSError (network-level error)"""
        # Mock OSError
        self.mock_socket.create_connection.side_effect = OSError('Network is unreachable')

        # Test
        result = self.segment.isReachableOnAddress(timeout=5)

        # Verify
        self.assertFalse(result)
        self.mock_logger.warning.assert_called_once()
        self.assertIn('Failed to connect', str(self.mock_logger.warning.call_args))

    def test_unexpected_exception(self):
        """Test unexpected exception handling"""
        # Mock unexpected exception
        self.mock_socket.create_connection.side_effect = RuntimeError('Unexpected error')

        # Test
        result = self.segment.isReachableOnAddress(timeout=5)

        # Verify
        self.assertFalse(result)
        self.mock_logger.warning.assert_called_once()
        self.assertIn('Unexpected error', str(self.mock_logger.warning.call_args))

    def test_socket_cleanup_on_exception(self):
        """Test that socket is properly closed even when close() raises exception"""
        # Mock socket that fails to close
        mock_sock_instance = Mock()
        mock_sock_instance.close.side_effect = Exception('Close failed')
        self.mock_socket.create_connection.return_value = mock_sock_instance

        # Test - should not raise exception even if close fails
        result = self.segment.isReachableOnAddress(timeout=5)

        # Verify - should still return True because connection succeeded
        self.assertTrue(result)
        mock_sock_instance.close.assert_called_once()

    def test_custom_timeout(self):
        """Test custom timeout parameter"""
        # Mock successful connection
        mock_sock_instance = Mock()
        self.mock_socket.create_connection.return_value = mock_sock_instance

        # Test with custom timeout
        result = self.segment.isReachableOnAddress(timeout=10)

        # Verify timeout was passed to create_connection
        self.assertTrue(result)
        self.mock_socket.create_connection.assert_called_once_with(('sdw1-1', 6000), timeout=10)

    def test_different_segment_addresses(self):
        """Test with different segment configurations"""
        # Test with IPv4 address
        segment_ipv4 = Segment(
            content=1,
            preferred_role='m',
            dbid=3,
            role='m',
            mode='s',
            status='u',
            hostname='sdw2',
            address='192.168.1.20',
            port=7000,
            datadir='/data/mirror1'
        )

        mock_sock_instance = Mock()
        self.mock_socket.create_connection.return_value = mock_sock_instance

        result = segment_ipv4.isReachableOnAddress(timeout=5)

        self.assertTrue(result)
        self.mock_socket.create_connection.assert_called_with(('192.168.1.20', 7000), timeout=5)

    def test_ipv6_address(self):
        """Test with IPv6 address"""
        # Test with IPv6 address
        segment_ipv6 = Segment(
            content=2,
            preferred_role='m',
            dbid=4,
            role='m',
            mode='s',
            status='u',
            hostname='sdw3',
            address='fe80::189c:bd63:fb06:29e2%en0',
            port=8000,
            datadir='/data/mirror2'
        )

        mock_sock_instance = Mock()
        self.mock_socket.create_connection.return_value = mock_sock_instance

        result = segment_ipv6.isReachableOnAddress(timeout=5)

        self.assertTrue(result)
        # Verify create_connection was called with IPv6 address
        self.mock_socket.create_connection.assert_called_with(('fe80::189c:bd63:fb06:29e2%en0', 8000), timeout=5)


#------------------------------- Mainline --------------------------------
if __name__ == '__main__':
    run_tests()
