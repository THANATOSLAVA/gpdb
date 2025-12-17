#!/usr/bin/env python2
import math
import os
import signal
import threading
import tempfile


from gppylib.recoveryinfo import RecoveryErrorType
from gppylib.commands.pg import PgBaseBackup, PgRewind, PgReplicationSlot
from gppylib.commands.unix import Rsync
from recovery_base import RecoveryBase, set_recovery_cmd_results
from gppylib.commands.base import Command, LOCAL, REMOTE, WorkerPool
from gppylib.commands.gp import SegmentStart
from gppylib.gparray import Segment
from gppylib.commands.gp import ModifyConfSetting
from gppylib.db import dbconn
from gppylib.db.catalog import RemoteQueryCommand
from gppylib.operations.get_segments_in_recovery import is_seg_in_backup_mode
from gppylib.operations.segment_tablespace_locations import get_segment_tablespace_oid_locations
from gppylib.commands.unix import get_remote_link_path
from gppylib.commands.unix import terminate_proc_tree
from gppylib.utils import check_path_in_list, chunk_files, get_file_list_diff


class RsyncFileChunk(Command):
    def __init__(self, name, file_chunk, source_dir, dest_dir, source_hostname):
        self.file_chunk = file_chunk
        self.source_dir = source_dir
        self.dest_dir = dest_dir
        self.source_hostname = source_hostname
        # cmdStr is a formality for Command, the real work is in run()
        Command.__init__(self, name, cmdStr="rsync_chunk")

    def run(self, validateAfter=False):
        temp_file_name = None
        try:
            with tempfile.NamedTemporaryFile(mode='w', delete=False) as temp_f:
                temp_file_name = temp_f.name
                relative_paths = [os.path.relpath(fp, self.source_dir) for fp in self.file_chunk]
                for path in relative_paths:
                    temp_f.write(str(path) + "\n")

            cmd = Rsync(
                name='Syncing chunk of files',
                srcFile=self.source_dir,
                dstFile=self.dest_dir,
                srcHost=self.source_hostname,
                checksum=True, relative=True, files_from=temp_file_name,
            )

            # Validate rsync results and normalize acceptable error codes.
            # During differential recovery, files can vanish between find and rsync:
            # - rc=23: File disappeared before stat() (e.g., xlogtemp renamed)
            # - rc=24: File vanished after listing (e.g., WAL recycled)
            # These are expected under high WAL activity and should not fail recovery.
            cmd.run(validateAfter=True)

            # Normalize acceptable rsync warnings to success for WorkerPool.check_results().
            # validate() doesn't raise exception for rc=23/24, but results object still
            # has the non-zero rc, which check_results() would see as failure.
            if cmd.results.rc in (23, 24):
                cmd.results.rc = 0

            self.set_results(cmd.get_results())

        except KeyboardInterrupt:
            pass

        finally:
            if temp_file_name and os.path.exists(temp_file_name):
                os.remove(temp_file_name)

class CustomSyncException(Exception):
    pass


class FullRecovery(Command):
    def __init__(self, name, recovery_info, forceoverwrite, logger, era):
        self.name = name
        self.recovery_info = recovery_info
        self.replicationSlotName = 'internal_wal_replication_slot'
        self.forceoverwrite = forceoverwrite
        self.era = era
        # FIXME test for this cmdstr. also what should this cmdstr be ?
        cmdStr = ''
        #cmdstr = 'TODO? : {} {}'.format(str(recovery_info), self.verbose)
        Command.__init__(self, self.name, cmdStr)
        #FIXME this logger has to come after the init and is duplicated in all the 4 classes
        self.logger = logger
        self.error_type = RecoveryErrorType.DEFAULT_ERROR

    @set_recovery_cmd_results
    def run(self):
        self.error_type = RecoveryErrorType.BASEBACKUP_ERROR
        cmd = PgBaseBackup(self.recovery_info.target_datadir,
                           self.recovery_info.source_hostname,
                           str(self.recovery_info.source_port),
                           replication_slot_name=self.replicationSlotName,
                           forceoverwrite=self.forceoverwrite,
                           target_gp_dbid=self.recovery_info.target_segment_dbid,
                           progress_file=self.recovery_info.progress_file)

        self.logger.info("Running pg_basebackup with progress output temporarily in %s" % self.recovery_info.progress_file)
        cmd.run(validateAfter=True)
        self.error_type = RecoveryErrorType.DEFAULT_ERROR
        self.logger.info("Successfully ran pg_basebackup for dbid: {}".format(
            self.recovery_info.target_segment_dbid))

        # Updating port number on conf after recovery
        self.error_type = RecoveryErrorType.UPDATE_ERROR
        update_port_in_conf(self.recovery_info, self.logger)

        self.error_type = RecoveryErrorType.START_ERROR
        start_segment(self.recovery_info, self.logger, self.era)


class IncrementalRecovery(Command):
    def __init__(self, name, recovery_info, logger, era):
        self.name = name
        self.recovery_info = recovery_info
        self.era = era
        cmdStr = ''
        Command.__init__(self, self.name, cmdStr)
        self.logger = logger
        self.error_type = RecoveryErrorType.DEFAULT_ERROR

    @set_recovery_cmd_results
    def run(self):
        self.logger.info("Running pg_rewind with progress output temporarily in %s" % self.recovery_info.progress_file)
        self.error_type = RecoveryErrorType.REWIND_ERROR
        cmd = PgRewind('rewind dbid: {}'.format(self.recovery_info.target_segment_dbid),
                       self.recovery_info.target_datadir, self.recovery_info.source_hostname,
                       self.recovery_info.source_port, self.recovery_info.progress_file)
        cmd.run(validateAfter=True)
        self.logger.info("Successfully ran pg_rewind for dbid: {}".format(self.recovery_info.target_segment_dbid))

        # Updating port number on conf after recovery
        self.error_type = RecoveryErrorType.UPDATE_ERROR
        update_port_in_conf(self.recovery_info, self.logger)

        self.error_type = RecoveryErrorType.START_ERROR
        start_segment(self.recovery_info, self.logger, self.era)


class DifferentialRecovery(Command):
    def __init__(self, name, recovery_info, logger, era, parallelRsyncDegree):
        self.name = name
        self.recovery_info = recovery_info
        self.era = era
        self.parallelRsyncDegree = parallelRsyncDegree
        self.logger = logger
        self.error_type = RecoveryErrorType.DEFAULT_ERROR
        self.replication_slot_name = 'internal_wal_replication_slot'
        self.replication_slot = PgReplicationSlot(self.recovery_info.source_hostname, self.recovery_info.source_port,
                                                  self.replication_slot_name)

        """
            rsync_exclude_list:
            1. List containing directories and files that should be excluded while taking backup. This list is prepared
               based on excludeDirContents and excludeFiles consts from postgres source file src/backend/backup/basebackup.c

            2. backup_label is present in excludeFiles list in src/backend/backup/basebackup.c as in case of 
               pg_basebackup, pg_start_backup() is queried in non-exclusive mode. pg_start_backup() in non-exclusive 
               mode does not create backup_label file so the backup_label (if present) belongs to other user who ran 
               pg_start_backup() in exclusive mode. backup_label is required by mirror to retrieve the wal location it 
               has to replay wals from so it's sent to mirror with tar files.

            3. backup_label has not been added in rsync_exclude_list that means it is sent to mirror during pg_data sync. 
               Reasons behind not excluding backup_label from pg_data sync:
                1. pg_start_backup() is executed in exclusive mode only by differential recovery which creates
                   backup_label on primary.
                2. So It's safe to copy backup_label file to mirror knowing that it is created by differential recovery 
                   as no other greenplum utility executes pg_start_backup() in exclusive mode at present.

            4. In future we will have to add backup_label in rsync_exclude_list if pg_start_backup needs be started in
               non-exclusive mode for differential recovery.
        """

        self.rsync_exclude_list = [
            "pg_log",  # logs are segment specific so it can be skipped
            "pgsql_tmp",
            "postgresql.auto.conf.tmp",
            "current_logfiles.tmp",
            "postmaster.pid",
            "postmaster.opts",
            "internal.auto.conf",
            "pg_dynshmem",
            # tablespace_map file is generated on call of pg_start_backup on primary, this file contains the target link
            # of the tablespace like 17264 /tmp/testtblspc/6.if we do not add this in exclude list the file will get
            # copied to the mirror.and after recovery, if we start the segment, because of the presence of the tablespace_map
            # file in mirror data_directory, it honors the file and recreates the symlinks as available in the tabespace_map file.
            # but the problem here is as the tablespace_map file has the content from the primary segment
            # it will create a wrong symlink for table space.
            "tablespace_map",
            "pg_notify/*",
            "pg_replslot/*",
            "pg_serial/*",
            "pg_stat_tmp/*",
            "pg_snapshots/*",
            "pg_subtrans/*",
            "pg_tblspc/*",  # excluding as the tablespace is handled in sync_tablespaces()
            "backups/*",
            "/db_dumps",  # as we exclude during pg_basebackup
            "gpperfmon/data",  # as we exclude during pg_basebackup
            "gpperfmon/logs",  # as we exclude during pg_basebackup
            "/promote",  # as we exclude during pg_basebackup
        ]
        self.total_files_to_sync = 0
        self.progress_msg_suffix = ""
        self.pool = None

    @set_recovery_cmd_results
    def run(self):
        self.logger.info("Running differential recovery with progress output temporarily in {}".format(
            self.recovery_info.progress_file))
        self.error_type = RecoveryErrorType.DIFFERENTIAL_ERROR

        """ Drop replication slot 'internal_wal_replication_slot' """
        if self.replication_slot.slot_exists() and not self.replication_slot.drop_slot():
            raise Exception("Failed to drop replication slot")

        """ start backup with label differential_backup """
        self.pg_start_backup()

        try:
            if not self.replication_slot.create_slot():
                raise Exception("Failed to create replication slot")

            """ rsync pg_data and tablespace directories including all the XLOG files """
            self.sync_pg_data()

            """ rsync tablespace directories which are out of pg-data-directory """
            self.sync_tablespaces()

        finally:
        # Backup is completed, now run pg_stop_backup which will also remove backup_label file from
        # primary data_dir
            if is_seg_in_backup_mode(self.recovery_info.source_hostname, self.recovery_info.source_port):
                self.pg_stop_backup()

        """ Write the recovery.conf and internal.auto.conf files """
        self.write_conf_files()

        """ sync pg_xlog directory and pg_control file just before starting the segment """
        self.sync_xlog_and_control_file()

        self.logger.info(
            "Successfully ran differential recovery for dbid {}".format(self.recovery_info.target_segment_dbid))

        """ Updating port number on conf after recovery """
        self.error_type = RecoveryErrorType.UPDATE_ERROR
        update_port_in_conf(self.recovery_info, self.logger)

        self.error_type = RecoveryErrorType.START_ERROR
        start_segment(self.recovery_info, self.logger, self.era)

    def sync_pg_data(self):
        self.logger.debug('Syncing pg_data of dbid {}'.format(self.recovery_info.target_segment_dbid))

        """
            Rsync options used:
                srcFile: source datadir
                dstFile: destination datadir or file that needs to be synced
                srcHost: source host
                exclude_list: to exclude specified files and directories to copied or synced with target
                delete: delete the files on target which does not exist on source
                checksum: to skip files being synced based on checksum, not modification time and size
                progress: to show the progress of rsync execution, like % transferred
        """

        # os.path.join(dir, "") will append a '/' at the end of dir. When using "/" at the end of source,
        # rsync will copy the content of the last directory. When not using "/" at the end of source, rsync
        # will copy the last directory and the content of the directory.
        self.progress_msg_suffix = "Syncing pg_data of dbid {}".format(self.recovery_info.target_segment_dbid)
        try:
            self.parallel_rsync(self.recovery_info.source_datadir, self.recovery_info.target_datadir)
        except Exception as e:
            raise Exception("Parallel rsync failed: {}".format(e))

    def get_paths_to_sync(self, dir_name, remote=True, fetch_files=True):
        self.logger.info("Getting paths to sync for dir {}".format(dir_name))
        if not remote:
            if not os.path.exists(dir_name):
                self.logger.debug("path {} does not exist, skipping".format(dir_name))
                return []

        cmdStr = 'find {} -type {}'.format(dir_name, 'f' if fetch_files else 'd')

        description = "Get list of paths on source" if remote else "Get list of paths on target"
        context = REMOTE if remote else LOCAL

        cmd = Command(
            description,
            cmdStr,
            ctxt=context,
            remoteHost=self.recovery_info.source_hostname if remote else None
        )
        try:
            cmd.run(validateAfter=True)
        except Exception as e:
            host = self.recovery_info.source_hostname if remote else "localhost"
            exception = "Failed to list paths in directory {} on host {}: {}".format(dir_name, host, e)
            raise Exception(exception)

        # Step 2: exclude the files present in exclude list
        # Normalize dir_name to ensure consistent handling of trailing slash
        # NOTE: Callers are currently inconsistent:
        #   - sync_pg_data() passes dir without trailing slash
        #   - sync_wals_and_control_file() adds trailing slash via os.path.join(..., "")
        #   - sync_tablespaces() adds trailing slash via os.path.join(..., "")
        # We normalize here to handle both cases and correctly extract relative paths.
        dir_name_normalized = dir_name.rstrip('/')
        path_list = cmd.get_results().stdout.strip().splitlines()
        filtered_paths = [
            file.strip() for file in path_list
            if file != "" and not check_path_in_list(file[len(dir_name_normalized) + 1:], self.rsync_exclude_list)
        ]
        return filtered_paths

    def update_processed_files(self):
        completed = self.pool.completed
        try:
            with open(self.recovery_info.progress_file, 'a') as log_file:
                # Calculate percentage progress
                if self.pool.assigned:
                    percent = int((completed * 100) / self.pool.assigned)

                processed_files_count = int((percent * self.total_files_to_sync) / 100)

                progress_msg = (
                    "{}% ".format(percent) +
                    "({} / {} files processed) ".format(processed_files_count, self.total_files_to_sync) +
                    ": {}\r".format(self.progress_msg_suffix)
                )
                log_file.write(progress_msg + '\n')

        except Exception as e:
            self.logger.warning(
                "Failed to update sync progress for dbid {}: {}".format(self.recovery_info.target_segment_dbid, e))

        return completed >= self.pool.assigned

    def delete_paths_only_on_target(self, paths_to_delete):
        """
        Deletes the list of files only present on the target.

        Args:
            paths_to_delete (list): List of absolute paths to delete from the target.
        """
        for path in paths_to_delete:
            try:
                if os.path.isfile(path) or os.path.islink(path):
                    os.remove(path)
                elif os.path.isdir(path):
                    os.rmdir(path)  # Only deletes empty directories
                else:
                    self.logger.warning("Path does not exist or unsupported type: %s", path)
            except Exception as e:
                raise Exception("Failed to delete %s: %s", path, e)

        self.logger.debug(
            "Successfully deleted {} files for dbid {}".format(paths_to_delete, self.recovery_info.target_segment_dbid))

    # Function to perform parallel rsync with a max limit
    def parallel_rsync(self, source_dir, dest_dir):
        self.logger.info("Starting parallel rsync from '%s' to '%s'", source_dir, dest_dir)

        self.pool = WorkerPool(numWorkers=self.parallelRsyncDegree, logger=self.logger)

        try:
            files_on_source = self.get_paths_to_sync(source_dir)
            files_on_target = self.get_paths_to_sync(dest_dir, remote=False)

            directories_on_source = self.get_paths_to_sync(source_dir, fetch_files=False)
            directories_on_target = self.get_paths_to_sync(dest_dir, remote=False, fetch_files=False)

            files_only_on_source, files_only_on_target = get_file_list_diff(files_on_source, files_on_target,
                                                                            source_dir, dest_dir)
            directories_only_on_source, directories_only_on_target = get_file_list_diff(directories_on_source,
                                                                                        directories_on_target,
                                                                                        source_dir, dest_dir)

            # merge the file and directory list in one on target, these paths should be removed
            files_only_on_target.extend(directories_only_on_target)
            self.delete_paths_only_on_target(files_only_on_target)

            self.total_files_to_sync = len(files_on_source)

            if not files_on_source:
                self.logger.debug("No files to sync while {} for segment with dbid {}".format(self.progress_msg_suffix,
                                                                                              self.recovery_info.target_segment_dbid))
                return

            if self.total_files_to_sync < self.parallelRsyncDegree:
                files_per_process = 1
            else:
                files_per_process = int(math.ceil(float(self.total_files_to_sync) / self.parallelRsyncDegree))

            file_chunks = list(chunk_files(files_on_source, files_per_process))

            for i, chunk in enumerate(file_chunks):
                cmd = RsyncFileChunk(
                    name='Syncing chunk {} of {}'.format(i + 1, len(file_chunks)),
                    file_chunk=chunk,
                    source_dir=source_dir,
                    dest_dir=dest_dir,
                    source_hostname=self.recovery_info.source_hostname
                )
                self.pool.addCommand(cmd)

            while not self.update_processed_files():
                self.pool.join(timeout=0.1)

            self.pool.check_results()
        except Exception as e:
            exception_msg = "Failed to sync {} with {} for segment with dbid {}: error: {}".format(source_dir, dest_dir,
                                                                                                   self.recovery_info.target_segment_dbid,
                                                                                                   e)
            with open(self.recovery_info.progress_file, "a") as f:
                f.write(exception_msg + "\n")
            raise Exception(exception_msg)
        finally:
            self.pool.haltWork()

    def pg_start_backup(self):
        sql = "SELECT pg_start_backup('differential_backup');"
        try:
            RemoteQueryCommand("Start backup", sql, self.recovery_info.source_hostname,
                               self.recovery_info.source_port).run()
        except Exception as e:
            raise Exception("Failed to query pg_start_backup() for segment with host {} and port {} : {}".format(
                self.recovery_info.source_hostname,
                self.recovery_info.source_port, str(e)))
        self.logger.debug("Successfully ran pg_start_backup for segment on host {}, port {}".
                          format(self.recovery_info.source_hostname, self.recovery_info.source_port))

    def pg_stop_backup(self):
        sql = "SELECT pg_stop_backup();"
        try:
            RemoteQueryCommand("Stop backup", sql, self.recovery_info.source_hostname,
                               self.recovery_info.source_port).run()
        except Exception as e:
            raise Exception("Failed to query pg_stop_backup() for segment with host {} and port {} : {}".
                            format(self.recovery_info.source_hostname, self.recovery_info.source_port, str(e)))

        self.logger.debug("Successfully ran pg_stop_backup for segment on host {}, port {}".
                          format(self.recovery_info.source_hostname, self.recovery_info.source_port))

    def write_conf_files(self):
        self.logger.debug(
            "Writing recovery.conf and internal.auto.conf files for dbid {}".format(
                self.recovery_info.target_segment_dbid))
        cmd = PgBaseBackup(self.recovery_info.target_datadir,
                           self.recovery_info.source_hostname,
                           str(self.recovery_info.source_port),
                           writeconffilesonly=True,
                           replication_slot_name=self.replication_slot_name,
                           target_gp_dbid=self.recovery_info.target_segment_dbid,
                           recovery_mode=False)
        self.logger.debug("Running pg_basebackup to only write configuration files")
        cmd.run(validateAfter=True)

    def sync_xlog_and_control_file(self):
        self.logger.debug("Syncing pg_xlog directory of dbid {}".format(self.recovery_info.target_segment_dbid))
        self.progress_msg_suffix = "Syncing pg_xlog of dbid {}".format(self.recovery_info.target_segment_dbid)
        # os.path.join(dir, "") will append a '/' at the end of dir. When using "/" at the end of source,
        # rsync will copy the content of the last directory. When not using "/" at the end of source, rsync
        # will copy the last directory and the content of the directory.
        try:
            self.parallel_rsync(os.path.join(self.recovery_info.source_datadir, "pg_xlog", ""), os.path.join(self.recovery_info.target_datadir, "pg_xlog", ""))
        except Exception as e:
            raise Exception("Parallel rsync failed: {}".format(e))

        self.logger.debug("Syncing pg_control file of dbid {}".format(self.recovery_info.target_segment_dbid))
        cmd = Rsync(name="Sync pg_control file",
                    srcFile=os.path.join(self.recovery_info.source_datadir, "global", "pg_control"),
                    dstFile=os.path.join(self.recovery_info.target_datadir, "global", "pg_control"), progress=True,
                    checksum=True,
                    srcHost=self.recovery_info.source_hostname)
        cmd.run(validateAfter=True)

    def sync_tablespaces(self):
        self.logger.debug(
            "Syncing tablespaces of dbid {} which are outside of data_dir".format(
                self.recovery_info.target_segment_dbid))

        # get the oid and tablespace locations
        tablespaces = get_segment_tablespace_oid_locations(self.recovery_info.source_hostname,
                                                       self.recovery_info.source_port)

        # clear all tablespace symlink for target.
        for file in os.listdir(os.path.join(self.recovery_info.target_datadir,"pg_tblspc")):
            file_path = os.path.join(self.recovery_info.target_datadir,"pg_tblspc",file)
            try:
                if os.path.isfile(file_path) or os.path.islink(file_path):
                    os.unlink(file_path)
            except Exception as e:
                raise Exception("Failed to remove link {} for dbid {} : {}".
                                format(file_path,self.recovery_info.target_segment_dbid, str(e)))

        for oid, tablespace_location in tablespaces:
            self.progress_msg_suffix = "Syncing tablespace of dbid {} for oid {}".format(self.recovery_info.target_segment_dbid, oid)
            # tablespace_location is the link path who's symlink is created at $DATADIR/pg_tblspc/{oid}
            # tablespace_location is the base path in which datafiles are stored in respective dbid directory.
            targetOidPath = os.path.join(self.recovery_info.target_datadir, "pg_tblspc", str(oid))
            targetPath = os.path.join(tablespace_location, str(self.recovery_info.target_segment_dbid))

            #if tablespace is not inside the datadir do rsync for copy, if it is inside datadirectory
            #files would have been copied while doing rsync for data dir.
            if not tablespace_location.startswith(self.recovery_info.source_datadir):
                srcOidPath = os.path.join(self.recovery_info.source_datadir, "pg_tblspc", str(oid))
                srcPath = get_remote_link_path(srcOidPath,self.recovery_info.source_hostname)

                # os.path.join(dir, "") will append a '/' at the end of dir. When using "/" at the end of source,
                # rsync will copy the content of the last directory. When not using "/" at the end of source, rsync
                # will copy the last directory and the content of the directory.
                try:
                    self.parallel_rsync(os.path.join(srcPath, ""), targetPath)
                except Exception as e:
                    raise Exception("Parallel rsync failed: {}".format(e))

            # create tablespace symlink for target data directory.
            os.symlink(targetPath, targetOidPath)


def start_segment(recovery_info, logger, era):
    seg = Segment(None, None, None, None, None, None, None, None,
                  recovery_info.target_port, recovery_info.target_datadir)
    cmd = SegmentStart(
        name="Starting new segment with dbid %s:" % (str(recovery_info.target_segment_dbid))
        , gpdb=seg
        , numContentsInCluster=0
        , era=era
        , mirrormode="mirror"
        , utilityMode=False)
    logger.info(str(cmd))
    cmd.run(validateAfter=True)


def update_port_in_conf(recovery_info, logger):
    logger.info("Updating %s/postgresql.conf" % recovery_info.target_datadir)
    modifyConfCmd = ModifyConfSetting('Updating %s/postgresql.conf' % recovery_info.target_datadir,
                                      "{}/{}".format(recovery_info.target_datadir, 'postgresql.conf'),
                                      'port', recovery_info.target_port, optType='number')
    modifyConfCmd.run(validateAfter=True)


#FIXME we may not need this class
class SegRecovery(object):
    def __init__(self):
        pass

    def main(self):
        recovery_base = RecoveryBase(__file__)

        def signal_handler(sig, frame):
            # Only handle signals in the main thread/process
            # In Python 2.7, main thread is the one with name 'MainThread'
            if threading.current_thread().name != 'MainThread':
                return
                
            recovery_base.logger.warning("Received termination signal, stopping gpsegrecovery")
            recovery_base.termination_requested = True

            while not recovery_base.pool.isDone():
                # Ignore the signal once the signal handler is invoked to
                # prevent multiple triggers of the signal handler.
                signal.signal(signal.SIGTERM, signal.SIG_IGN)
                # gpsegrecovery will be the parent for all the child processes (pg_basebackup/pg_rewind/rsync)
                # NOTE: Since we are ignoring the SIGTERM above, the child will also inherit the same behaviour,
                # hence use a different signal to terminate.
                terminate_proc_tree(pid=os.getpid(), sig=signal.SIGINT, timeout=60, include_parent=False)

        signal.signal(signal.SIGTERM, signal_handler)

        recovery_base.main(
            self.get_recovery_cmds(recovery_base.seg_recovery_info_list, recovery_base.options.forceoverwrite,
                                   recovery_base.logger, recovery_base.options.era,
                                   recovery_base.options.parallel_rsync_degree))

    def get_recovery_cmds(self, seg_recovery_info_list, forceoverwrite, logger, era, parallelRsyncDegree):
        cmd_list = []
        for seg_recovery_info in seg_recovery_info_list:
            if seg_recovery_info.is_full_recovery:
                cmd = FullRecovery(name='Run pg_basebackup',
                                   recovery_info=seg_recovery_info,
                                   forceoverwrite=forceoverwrite,
                                   logger=logger,
                                   era=era)
            elif seg_recovery_info.is_differential_recovery:
                cmd = DifferentialRecovery(name='Run rsync',
                                           recovery_info=seg_recovery_info,
                                           logger=logger,
                                           era=era,
                                           parallelRsyncDegree=parallelRsyncDegree)
            else:
                cmd = IncrementalRecovery(name='Run pg_rewind',
                                          recovery_info=seg_recovery_info,
                                          logger=logger,
                                          era=era)
            cmd_list.append(cmd)
        return cmd_list


if __name__ == '__main__':
    SegRecovery().main()
