#!/usr/bin/env python
#
# Copyright (c) Greenplum Inc 2008. All Rights Reserved.
#
# Greenplum DB related utility functions

import os
import re
from contextlib import closing

from gppylib.commands.base import Command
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


