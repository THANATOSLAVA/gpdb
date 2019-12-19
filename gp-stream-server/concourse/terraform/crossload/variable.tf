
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

variable "name_prefix" {
    default = "crossload-"
}

variable "crossload_machine_type" {
  default = "n1-standard-8"
}

variable "crossload_disk_image" {
  default = "data-gpdb-clients/gpss-cross-load"
}

variable "crossload_disk_type" {
  default = "pd-ssd"
}

variable "crossload_disk_size" {
  default = "100"
}
