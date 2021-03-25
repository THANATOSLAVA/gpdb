## Prerequisite

- GPDB has to be installed on the same machine first. The header and lib files are needed to build the extension.
- The extension build system will only install the extension to the local machine. The extension needs to be installed manually for the remote segments.
- Minimal cmake version `3.12`.

## Build & Install

### Get source code

Clone the gp-stream-server

```sh
git clone git@github.com:pivotal/gp-stream-server.git
cd gp-stream-server
```

Update sub-modules

```sh
git submodule update --init
```

Create a directory for build output. Please notice that it is possible to have multiple build directories for different purpose at the same time. e.g.: `build_gpdb5` and `build_gpdb6` for different GPDB versions.

```sh
mkdir build
cd build
```

### Configure

#### Configure with the dependencies built from source

The build system determines the GPDB version by the path of `pg_config`. There are two ways to tell the build script which GPDB to be built with.

By `PG_CONFIG` cmake argument (recommended):

```
cmake ../extensions -DPG_CONFIG=/home/dev/gpdb5/bin/pg_config
```

Or source the `greenplum_path.sh` first, then run cmake without the argument:

```
cmake ../extensions
```

#### Configure with the pre-built dependencies

To reduce the build time, CI uses pre-built dependencies. Specify `GPSS_DEP_BASE_DIR` to configure the pre-built dependencies:

```
cmake ../extensions -DPG_CONFIG=/home/dev/gpdb5/bin/pg_config -DGPSS_DEP_BASE_DIR=/home/dev/dep
```

### Build

Start build

```
cmake --build . -j
```

or

```
make -j
```

Please notice that `cmake --build . -j` would be significantly faster since it is able to parallelize as much as possible. With plain `make`, some external project cannot be build in parallel if they are not cmake project.

### Install

Install the extension to the GPDB directory:

```
make install
```

## Run regress tests

Generate the test data:

```
make gen_test_data
```

Start the test:

```
make installcheck
```

It is also able to generate data for a specific test or run a specific test. Use `make help` to show the targets. The targets like `gen_test_data_xxx` and `installcheck_xxx` are for those purposes.

```sh
$> make help
...
... gen_test_data
... gen_test_data_avro
... gen_test_data_delimiter
... gen_test_data_protobuf
... installcheck
... installcheck_avro_fmt
... installcheck_binary_fmt
... installcheck_delimiter_fmt
... installcheck_json_fmt
... installcheck_kafka_fmt
... installcheck_protobuf_fmt
... installcheck_text_fmt
...
```

## Uninstall extension

There is no target provided for uninstalling. However, the cmake recorded all the install files in `install_manifest.txt`. So just do:

```
xargs rm < install_manifest.txt
```

## Tips

- **Do NOT change the PG_CONFIG argument after the build structure is generated.**
- `make VERBOSE=1` can be used to debug build script.
- The `compile_commands.json` will be generated after calling cmake which can be used for code completion.
- Use `cmake -DCMAKE_BUILD_TYPE=Debug` to build the debug version.
- To switch to a non-default compiler, use `CC=clang CXX=clang++ cmake` to initialize the build.

## CMakeLists.txt conventions

- Always use the cmake way to solve the problem if it is possible. If a target can be delta-buildable, make it be.

- Use all capital characters for variables which is global. "Global" means an non-related cmake project can include the extension project and use the variable. e.g.:

```
set(GPSS_VERSION 1.3.2)
```

- Extension project only variables should start with an lower-case. (If the variable is no supposed to be used out of the extension project).

```
set(gpss_installtest_TARGETS)
```

- Temporary variables (not used outside the macro or outside the module) should start with an underscore.

```
set(_tmp_STR)
```
