
variable "env_name" {}
variable "build_id" {}
variable "build_name" {}
variable "build_job_name" {}
variable "build_pipeline_name" {}
variable "build_team_name" {}
variable "atc_external_url" {}

variable "region" {}

variable "region_zone" {}

variable "project" {}


variable "segment_machine_type" {
  default = "n1-standard-8"
}

variable "segment_hosts" {
  default = "2"
}

variable "kafka_machine_type" {
  default = "n1-standard-8"
}

variable "etl_machine_type" {
  default = "n1-highcpu-8"
}
