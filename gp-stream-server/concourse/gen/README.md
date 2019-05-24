#Notice

gen tool mainly depends on concourse atc package to decode the yaml file. In order to minimize the
go package dependency, we picked up the following concourse source code and made little modification to free it from
the unnecessary third-party dependency in gen project

* build.go
* config.go
* decode_hook.go
* job.go
* job_config.go
* resource_types.go
* task.go