# Python3 Support

## Building plpython3u with python 3:

The below steps are inspired from the [CMakeLists.txt in the gp-plpython3-pkg repo](https://github.gwd.broadcom.net/TNZ/gp-plpython3-pkg/blob/20a065abab3451c5176b6918a06ff6f0b7f482b9/CMakeLists.txt#L92-L107). After building 6X as normal with python2 follow the below steps to build the plpython3u extension.

- **Note:** Do not source greenplum_path.sh!
- First run `make clean`
- **Note:** Newer versions of python fail when making plpython below `make -C src/pl/plpython` with `plpython.h:124:10: fatal error: eval.h: No such file or directory` since eval.h was removed in python 3.11. For now GPDB 7 only supports python versions with eval.h.
- Using pyenv:
  - pyenv install 2.7.18 3.9.22
  - pyenv local 2.7.18 3.9.22
  - Verify `python --version` shows python 2.7
- Run the following while updating the GPHOME variable and configure to match your setup
```BASH
export PYTHON=~/.pyenv/versions/3.9.22/bin/python3
export PYTHONPATH=~/.pyenv/versions/3.9.22/include/python3.9
export PYTHONHOME=
export GPHOME=/usr/local/gpdb6

./configure --prefix=$GPHOME CFLAGS=-O0 CXXFLAGS=-O0 --disable-orca --enable-depend --enable-debug --enable-cassert --disable-gpcloud --without-perl --with-python --with-gssapi --with-libxml

make -C src/backend/utils errcodes.h fmgroids.h && 
cp src/backend/utils/errcodes.h src/backend/utils/fmgroids.h src/include/utils &&
make -C src/pl/plpython -j 8

make -C src/pl/plpython install
```
- Log into the database and create the extension with `CREATE EXTENSION plpython3u;` and follow the below section on using plpython3u
- If you encounter the following error when creating the extension run `make clean` in the GPDB folder and restart the building steps.
```SQL
test=# CREATE EXTENSION plpython3u;
ERROR:  could not load library "/usr/local/gpdb6/lib/postgresql/plpython3.so": /usr/local/gpdb6/lib/postgresql/plpython3.so: undefined symbol: PyString_FromStringAndSize (dfmgr.c:237)
```

**Note:** If you encounter the following error when building it means you are building GPDB6 with python3, we need build GPDB6 with python2, then clean the build output and build plpython only.

```BASH
--- PyGreSQL
Traceback (most recent call last):
  File "/home/gpadmin/workspace/gpdb6/gpMgmt/bin/pythonSrc/PyGreSQL-4.0/setup.py", line 45, in <module>
    raise Exception("PyGreSQL %s requires a Python 2 version"
Exception: PyGreSQL 4.0 requires a Python 2 version newer than 2.2.
make[2]: *** [Makefile:80: pygresql] Error 1
```

## Using plpython3u:
```
# Ensure your environment include the SAME python version as the build environment, in our example is Python3.6.
# If you install Python in a non-system folder, you also need to add $PYTHONHOME/lib into your shared library path.
yum install -y python36-devel

# Install Python3 packages:
wget https://bootstrap.pypa.io/get-pip.py
python3 get-pip.py
pip3 install numpy

# Test Python3 support in GPDB 
CREATE LANGUAGE plpython3u;
CREATE FUNCTION import_succeed() returns text AS $$
  import sys
  import numpy
  return "succeeded, as expected"
$$ LANGUAGE plpython3u;
SELECT import_succeed();

CREATE TYPE named_value AS (
         name  text,
         value  integer);

CREATE OR REPLACE FUNCTION make_pair_sets (name text)
RETURNS SETOF named_value AS $$
  import numpy as np
  return ((name, i) for i in np.arange(1))
$$ LANGUAGE plpython3u;

SELECT * from make_pair_sets('test');
```

