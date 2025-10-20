import sys

if sys.platform.startswith('linux'):
    try:
        # Note: GreenplumPython requires psycopg2, to avoid shared libraries
        # conflicts, we need to load the libpq.so from system library first.
        from ctypes import CDLL
        # On RHEL8/RHEL9/AmazonLinux2023, libpq.so exists in /usr/lib64/libpq.so.5
        CDLL('/usr/lib64/libpq.so.5')
    except Exception as e:
        # We also support installing greenplumpython using wheel package and if
        # there's no libpq.so.5 in the system path we can fall back to the one
        # that psycopg2-binary provides.
        pass
else:
    # On Windows, we didn't change the library lookup path in greenplum_clients_path.sh
    # so we don't need to change it here.
    pass

from greenplumpython import config
from greenplumpython.dataframe import DataFrame
from greenplumpython.db import Database, database
from greenplumpython.expr import Expr
from greenplumpython.func import create_aggregate  # type: ignore
from greenplumpython.func import create_column_function  # type: ignore
from greenplumpython.func import create_function  # type: ignore
from greenplumpython.func import aggregate_function, function
from greenplumpython.op import operator
from greenplumpython.type import type_
