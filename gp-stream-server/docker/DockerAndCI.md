## Design target

- Same dockers (all supported distros) for both development & CI.
- Out-of-box experience.
- All run time dependencies should be installed within the Dockerfile.
- All build & verification tasks can be run locally with one line command. All default command line arguments just works for the daily development.

```
./docker/bin/run_task.sh build_formatter test_formatter [-d gpdb6-centos7]
```

- Dependency components can be start alone for development.

```
./docker/bin/start_gp.sh [-d gpdb6-centos7]
```

- Easily execute docker and run command.

```
./docker/bin/execute.sh [-d gpdb6-centos7]
$in_docker> make gpss
$in_docker> make cmde2e
```

- Docker should contain a default gpdb package for easy development life, but can be replaced for CI verification.
- A solid way to check whether there are missing dynamic libraries for the final binary.


## Dockerfile

- Based on the `gcr.io/data-gpdb-public-images/xx_xx_test` image. It has almost all the build dependency we need, and it is smaller than the `xxx_xxx_build` one. Also we need to check the dynamic link dependencies against this one.
- golang needs to be installed.
- ginkgo needs to be installed.
- gdb and dlv (?)
- setup kerbos
- java and confluent-kafka
- a default version of gpdb
- a default user `gpadmin`
- cmake
- Test scripts to ensure all above have been setup in Dockerfile.
- Scripts to publish the docker image.

## CI

- Remove the `dependency` pipeline
- git hooks to trigger the dev pipeline automatically
- Simplify the pipelines. formatter build + test / gpss build + test (Maybe even put everything into one?)
- Share the same script to run task on CI and dev machine.
- No dependencies should be installed when running task. Dependency should exist in docker already.
- the version of the docker image should be recorded which helps to reproduce the issue at the given version.
- Specify the gpdb version in pipeline yaml if needed.

## Plan

- gpdb6_centos7 image
- test framework to verify dockerimage
- other imamges
- automation of publishing docker
- rewrite dev pipeline
- other pipelines
