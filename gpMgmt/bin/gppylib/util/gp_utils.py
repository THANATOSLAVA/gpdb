#!/usr/bin/env python
#
# Copyright (c) Greenplum Inc 2008. All Rights Reserved.
#
# Greenplum DB related utility functions

import os
import re
import threading
from contextlib import closing

from gppylib.commands.base import Command, REMOTE
from gppylib.commands.pg import PgControlData
from gppylib.commands import base
from gppylib.db import dbconn
from gppylib import gplog

logger = gplog.get_default_logger()

def get_gp_prefix(masterDatadir):
    base = os.path.basename(masterDatadir)
    idx = base.rfind('-1')
    if idx == -1:
        return None
    return base[0:idx]

# returns startup recovery remaining bytes
def get_startup_recovery_remaining_bytes(hostname, port, datadir):
    """
        To get Wal file that is being currently recovered, grep the startup process of the segment.
        the process looks like below and contains the walfilename
        gpadmin   107792  107771  1 08:41 ?        00:00:01 postgres: 21000, startup process   recovering 000000010000000000000004
    """

    cmd_str = "ps -ef | grep '{}' ".format(port)
    cmd = Command(name='Running Remote command: {}'.format(cmd_str), cmdStr=cmd_str, ctxt=base.REMOTE, remoteHost=hostname)
    cmd.run(validateAfter=False)
    if cmd.get_return_code() != 0:
        if cmd.get_return_code() != 1:
            logger.debug("Command {} failed. err: {}".format(cmd_str, cmd.get_stderr()))
        else:
            logger.debug("No postgres process running on host {} and port {}".format(hostname, port))
        return

    regex_pattern = re.compile('postgres:\s+[0-9]+,\s+startup\s+process\s+recovering\s+[0-9A-F]{24}')
    match_string = re.search(regex_pattern, cmd.get_stdout())
    if match_string is None:
        logger.debug("No startup recovery process running on host {} and port {}".format(hostname, port))
        return

    recovery_walfile = match_string.group().split(" ")[-1]
    if len(recovery_walfile) != 24:
        logger.debug("Could not fetch startup recovery walfilename")
        return

    try:
        with closing(dbconn.connect(dbconn.DbURL())) as conn:
            wal_segment_size_bytes = dbconn.execSQLForSingleton(conn, "SELECT ps.setting::int FROM pg_show_all_settings() "
                                                                 "ps WHERE ps.name = 'wal_segment_size';")
    except Exception as e:
        logger.debug("Failed to get wal_segment_size, "
                     "err: {}".format(str(e)))
        return

    try:
        recovering_walfile_tli, recovering_walfile_segno = split_walfile_name(recovery_walfile, wal_segment_size_bytes)
    except Exception as e:
        logger.debug("Failed to split walfile_name, err: {}".format(str(e)))
        return

    # Get the last valid walfile name from pg_wal directory
    cmd = Command(name='Get last valid walfile', cmdStr="pg_xlogdump -p  {}/pg_xlog -t {} --last-valid-walname".format(datadir, int(recovering_walfile_tli)), ctxt=base.REMOTE, remoteHost=hostname)
    cmd.run(validateAfter=False)
    if cmd.get_return_code() != 0:
        logger.debug("Could not fetch last valid walfile name")
        return
    last_valid_walfile = cmd.get_stdout().strip()

    current_walfile_bytes = recovering_walfile_segno*wal_segment_size_bytes
    try:
        tli, final_segno = split_walfile_name(last_valid_walfile, wal_segment_size_bytes)
        final_walfile_bytes = final_segno * wal_segment_size_bytes
    except Exception as e:
        logger.debug("Failed to split walfile_name, err: {}".format(str(e)))
        return

    startup_recovery_remaining_bytes = final_walfile_bytes - current_walfile_bytes

    return startup_recovery_remaining_bytes


# GPDB_16_MERGE_FIXME: Use pg_split_walfile_name() when it becomes available and remove below function.
def split_walfile_name(fname, wal_segment_size):
    # Convert fname to uppercase, simulating pg_toupper behavior
    fname_upper = fname.upper()

    XLOG_FNAME_LEN = 24

    # Simulate IsXLogFileName function
    def is_xlog_file_name(fname):
        valid_chars = set("0123456789ABCDEF")
        return len(fname) == XLOG_FNAME_LEN and all(char in valid_chars for char in fname)

    if not is_xlog_file_name(fname_upper):
        raise ValueError("Invalid WAL file name \"{}\"".format(fname))

    # Simulate the XLogFromFileName function to extract tli and segno
    # Assuming wal_segment_size is provided
    def xlog_from_file_name(fname, wal_segsz_bytes):
        tli = int(fname[:8], 16)
        log = int(fname[8:16], 16)
        seg = int(fname[16:24], 16)
        segno = log * (0x100000000 // wal_segsz_bytes) + seg
        return tli, segno

    tli, segno = xlog_from_file_name(fname_upper, wal_segment_size)

    return tli, segno


class Banner(object):
    """
    A thread-safe class for removing banner messages from command output.

    This class provides functionality to:
    - Remove banner messages from strings (stdout and stderr separately)
    - Cache banner information per host for both stdout and stderr
    - Detect banners by executing remote commands
    - Use thread locks for safe concurrent access
    """

    # TODO Cache TTL (time-to-live) to expire stale entries
    # TODO Optional size limits to prevent unbounded growth
    # Class-level cache and lock for all instances
    _stdout_cache = {}  # host -> stdout banner mapping
    _stderr_cache = {}  # host -> stderr banner mapping
    _lock = threading.RLock()  # Reentrant lock for thread safety
    _default_banner = "NOT_SET_BANNER"

    def __init__(self):
        """Initialize the Banner class."""
        pass

    @staticmethod
    def remove_banner(host, input_string):
        """
        Remove banner message from the input string for the specified host.

        Args:
            host (str): The host machine name
            input_string (str): The input string that may contain banner messages

        Returns:
            str: The input string with banner messages removed

        This method:
        1. Checks if banner is cached for the host
        2. If not cached, determines banner by executing remote command
        3. Removes the banner from the input string
        4. Uses thread lock to ensure thread-safe operations
        """
        if not input_string:
            return input_string

        # Get or determine banner for this host
        stdout_banner, stderr_banner = Banner._get_banners_for_host(host)

        # Try to remove both stdout and stderr banners
        result = input_string
        if stdout_banner and stdout_banner.strip() and stdout_banner != Banner._default_banner:
            result = Banner._remove_banner_from_string(result, stdout_banner)
        if stderr_banner and stderr_banner.strip() and stderr_banner != Banner._default_banner:
            result = Banner._remove_banner_from_string(result, stderr_banner)

        return result

    @staticmethod
    def remove_banner_std_out(host, input_string):
        """
        Remove stdout banner message from the input string for the specified host.

        Args:
            host (str): The host machine name
            input_string (str): The input string that may contain stdout banner messages

        Returns:
            str: The input string with stdout banner messages removed
        """
        if not input_string:
            return input_string

        stdout_banner, _ = Banner._get_banners_for_host(host)
        if not stdout_banner or not stdout_banner.strip() or stdout_banner == Banner._default_banner:
            return input_string

        return Banner._remove_banner_from_string(input_string, stdout_banner)

    @staticmethod
    def remove_banner_std_err(host, input_string):
        """
        Remove stderr banner message from the input string for the specified host.

        Args:
            host (str): The host machine name
            input_string (str): The input string that may contain stderr banner messages

        Returns:
            str: The input string with stderr banner messages removed
        """
        if not input_string:
            return input_string

        _, stderr_banner = Banner._get_banners_for_host(host)

        if not stderr_banner or not stderr_banner.strip() or stderr_banner == Banner._default_banner:
            return input_string

        return Banner._remove_banner_from_string(input_string, stderr_banner)

    @staticmethod
    def _get_banners_for_host(host):
        """
        Get the stdout and stderr banners for a host, either from cache or by detection.

        Args:
            host (str): The host machine name

        Returns:
            tuple: (stdout_banner, stderr_banner) for the host
        """
        with Banner._lock:
            if host in Banner._stdout_cache and host in Banner._stderr_cache:
                return Banner._stdout_cache[host], Banner._stderr_cache[host]

            # Detect banners by executing remote command
            stdout_banner, stderr_banner = Banner._detect_banners(host)
            Banner._stdout_cache[host] = stdout_banner
            Banner._stderr_cache[host] = stderr_banner

            return stdout_banner, stderr_banner

    @staticmethod
    def _detect_banners(host):
        """
        Detect stdout and stderr banners by executing a remote command on the host.

        Args:
            host (str): The host machine name

        Returns:
            tuple: (stdout_banner, stderr_banner) or (default_banner, default_banner) if none found
        """
        try:
            # Banner message only come for remote context , not LOCAL
            cmd = Command("detect_banner",
                          cmdStr='echo ""',
                          ctxt=REMOTE,
                          remoteHost=host)
            cmd.run()

            if not cmd.was_successful():
                logger.debug("Failed to detect banners for host %s", host)
                return Banner._default_banner, Banner._default_banner

            stdout_banner = cmd.get_stdout()
            stderr_banner = cmd.get_stderr()

            # If stdout is empty, use stderr as stdout banner
            if not stdout_banner.strip():
                stdout_banner = Banner._default_banner

            if not stderr_banner.strip():
                stderr_banner = Banner._default_banner

            return stdout_banner, stderr_banner

        except Exception as e:
            # Log error and return default banner
            logger.warning("Failed to detect banners for host %s: %s", host, str(e))
            return Banner._default_banner, Banner._default_banner

    @staticmethod
    def _remove_banner_from_string(input_string, banner):
        """
        Remove banner message from input string.

        Args:
            input_string (str): The input string that may contain banner
            banner (str): The banner message to remove

        Returns:
            str: The input string with banner removed from start and end only
        """
        if not banner.strip() or banner == Banner._default_banner:
            return input_string

        process_string = input_string

        # Remove banner from the start of the string (only once)
        if process_string.startswith(banner):
            process_string = process_string[len(banner):]
            # No need to remove banner again , banner will only come one time
            return process_string

        # Remove banner from the end of the string (only once)
        if process_string.endswith(banner):
            process_string = process_string[:-len(banner)]

        return process_string

    @staticmethod
    def get_cached_banner(host):
        """
        Get the cached banners for a host without detection. (useful for testing).

        Args:
            host (str): The host machine name

        Returns:
            tuple: (stdout_banner, stderr_banner) or (None, None) if not cached
        """
        with Banner._lock:
            stdout_banner = Banner._stdout_cache.get(host)
            stderr_banner = Banner._stderr_cache.get(host)
            return stdout_banner, stderr_banner

    @staticmethod
    def set_banner_for_host(host, stdout_banner, stderr_banner):
        """
        Manually set the banners for a host (useful for testing).

        Args:
            host (str): The host machine name
            stdout_banner (str, optional): The stdout banner message to set
            stderr_banner (str, optional): The stderr banner message to set
        """
        with Banner._lock:
            Banner._stdout_cache[host] = stdout_banner
            Banner._stderr_cache[host] = stderr_banner

    @staticmethod
    def get_cache_info():
        """
        Get information about the current cache state. (useful for testing).

        Returns:
            dict: Cache information including host count and hosts
        """
        with Banner._lock:
            return {
                'stdout_host_count': len(Banner._stdout_cache),
                'stderr_host_count': len(Banner._stderr_cache),
                'stdout_hosts': list(Banner._stdout_cache.keys()),
                'stderr_hosts': list(Banner._stderr_cache.keys()),
                'default_banner': Banner._default_banner
            }

    @staticmethod
    def determine_banners_for_hosts(hosts):
        """
        Automatically determine banners for a list of hosts.

        This method will detect banners for all hosts in the list and cache them.
        It's more efficient than calling remove_banner for each host individually
        when you need to process multiple hosts.

        Args:
            hosts (list): List of host machine names

        Returns:
            dict: Dictionary mapping host names to their detected banners (stdout, stderr)
        """
        if not hosts:
            return {}

        results = {}

        for host in hosts:
            if host not in Banner._stdout_cache or host not in Banner._stderr_cache:
                # Detect banners for this host
                stdout_banner, stderr_banner = Banner._detect_banners(host)
                Banner._stdout_cache[host] = stdout_banner
                Banner._stderr_cache[host] = stderr_banner
                results[host] = (stdout_banner, stderr_banner)
            else:
                # Use cached banners
                results[host] = (Banner._stdout_cache[host], Banner._stderr_cache[host])

        return results
