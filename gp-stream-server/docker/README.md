## TLDR

### Login with gcloud

```sh
gcloud auth login
# configure Docker
gcloud auth configure-docker
```

If you got this error:
"AccessDeniedException: 403 xxx does not have storage.objects.list access to the Google Cloud Storage bucket."
You need to set a key to gain the authorization:
-  find the value "$concourse-gcs-resources-service-account-key" in this repo:"https://github.com/pivotal/gp-continuous-integration"
-  Save the value in a xxx.json file
-  Run `gcloud auth activate-service-account --key-file=xxx.json` to save the key.
See more information at https://cloud.google.com/container-registry/docs/advanced-authentication#gcloud-helper .

### Pull docker images into development evironment

```sh
docker pull asia.gcr.io/data-gpdb-clients/gpss-centos7:latest

```

Or you can just build the image locally, See below.

### Build the docker images locally

```sh
cd gpss_src
# this will build the default image
./docker/bin/build_image.sh
```

### Start docker for development

```sh
# Start the default docker container for development
./docker/bin/run.sh

# Enter the current gpss source code directory inside docker
$ /home/gpadmin> cd gpss_src
# Run unit test
$ /home/gpadmin/gpss_src> make unittest
```

### Start docker with a different gpdb version

```sh
DEFAULT_GPDB=gpdb6 ./docker/bin/run.sh
```

### Other options for `run.sh` command

See more options for `run.sh` by

```sh
./docker/bin/run.sh -h

```
### Run tasks locally

```sh
# List all available tasks
./docker/bin/run_task.sh -l

# Run all default tasks in docker with the current gpss source tree
./docker/bin/run_task.sh

# Run all default tasks in docker with a specific gpdb version
DEFAULT_GPDB=gpdb6 ./docker/bin/run_task.sh

# Run a specific task
./docker/bin/run_task.sh build

# Run specific tasks according to the given order
./docker/bin/run_task.sh build test_gpkafka
```

## Directory Structure

- `bin` -- scripts run on the dev machine.
- `docker_bin` -- scripts run inside docker.
- `images` -- Dockerfiles for building images. sub-directories with a `_abi` suffix are used for ABI testing pipelines.
- `tmp` -- temparary directory for building & running docker

## How To

### How to modify and push an existing image

1. Make changes on the Dockerfile

- If staging docker image is needed, change the `dockerimages/Dockerfile.share` first.
- Change the specific Dockerfile. e.g.: `docker/images/centos7/Dockerfile`.
- Add a proper test if needed in `docker/docker_bin/task_test_image.sh`.

2. Build and do basic test locally

```
./docker/bin/build_image.sh centos7
```

3. Build and test the current gpss

```
DEFAULT_DISTRO=centos7 ./docker/bin/run_task.sh
```

4. Bump the tag number for that image

```
echo v2 > ./docker/images/centos7/tag
```

5. Add your changes to git and push. Create a PR

6. Get your PR reviewed

7. Fly the pipeline to start baking the image

```
fly -t client set-pipeline -p gpss_docker_baking \
        -c concourse/pipelines/docker_baking.yml \
        -l ~/workspace/gp-continuous-integration/secrets/gpss-secrets.dev.yml \
        -v gpss-git-branch=<branch-name> \
        -v github-access-token=<github-token>
```

8. Go to the pipeline URL and trigger the image baking. The pipeline will build the image and do all the tests then push it if everything works.

### How to add a new gpss build/test task

1. Create a script in `./docker/docker_bin/task_xxx.sh`. It has to be named with a prefix `task_`. `xxx` is the task name.

```sh
#!/bin/bash

set -ex

echo "This is a test!"
echo "All passed!"

```

2. Try the task locally.

```sh
./docker/docker_bin/run_task.sh xxx
```

3. Modify the relevant concourse pipelines

- If it is deigned to use the default gpdb comes with the docker image, set `GPDB_BIN_PATH` in the yaml file. Like:

```
GPDB_BIN_PATH: /home/gpadmin/gpdb5.tar.gz
```

- If it is deigned to use a external gpdb binary release, the binary release needs to be get as a concourse resource and named as `gpdb_bin`.

```yaml
resources:
- name: bin_gpdb6_centos7
  type: gcs
  source:
    bucket: {{gpdb6-bin-bucket-name}}
    json_key: {{concourse-gcs-resources-service-account-key}}
    regexp: server/published/gpdb6/server-rc-(.*)-rhel7_x86_64.tar.gz

# ...
# Name it as gpdb_bin so it will be put into $WORK_DIR/gpdb_bin
  - get: gpdb_bin
    resource: bin_gpdb5_centos7
```

**NOTE**

- Keep in mind that if a thing can be done on CI and DEV env both, it will be much easier to debug.
- If there are extra dependencies needed for the newly added task, think about to put it into the docker first. It make development life easier. Always try to avoid to have package installation ('yum install'...) in the task script.
- If the task need some special settings for the gpdb/kafka/etc., try to make the setting for the whole environment by putting the settings into `deploy_xxx.sh`. Change the settings at the run time usually causes confusion and flaky test.
- `LD_LIBRARY_PATH` has too much magic, if you have a chance, always try to avoid setting it. (`greenplum_path.sh` is the most irresponsible script I have ever seen.)
- If there is a packaging need for the pipeline, do the packing in the root's `CMakeLists.txt`. Add a target like `gpss_rpm`. So the package can be even created locally, easier for debug.

## Gotchas

### libkrb5/libssl/librdkafka linking issue

GPDB5 ships its own version of kerberos libraries which creates a huge mess for everything.

- **gpdb5** depends on its own libssl and libkrb5. So after source `greenplum_path.sh`, the `LD_LIBRARY_PATH` will have its `lib` in front of everything.
- **librdkafka** needs to link with `libssl.so`/`libcrypt.so`/`libkrb5.so`.
- **gpss** needs librdkafka.
- **kinit** always linked with system's `libkrb5.so`
- **gpss** uses **librdkafka** which will call **kinit**.

So whenever **gpss** is started with kerberos settings, `greenplum_path.sh` should not be sourced, or the system's lib path is before gpdb's. This is because of **We cannot change the dependencies of system's 'kinit'** . In the user's environment, the problem also exists. See https://www.pivotaltracker.com/n/projects/2003575 for more information about how use work around the issue.

The old build system links with gpdb's lib when compile librdkafka. And it doesn't seem to be necessary. To allign with the old build behaviour, use `cmake .. -DUSE_GPDB_SSL=true`. Also, there is a cmake target `link_check` to check if the executables are linked with GPDB5's openssl correctly.

## FAQ

#### could not open extension control file \"/usr/local/greenplum-db-devel/share/postgresql/extension/gpss.control\": No such file or directory

When docker starts, the gpdb will be a fresh installation. The gpss extension needs to be installed.

```
cd gpss_src
mkdir build
cd build
cmake ..
cd extension
make install -j
```
