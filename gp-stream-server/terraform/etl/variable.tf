variable "name_prefix" {}

variable "custom_ssh_key" {
  default = ""
}

variable "subnet_name" {}

variable "etl_machine_type" {
  default = "n1-highcpu-16"
}

variable "etl_disk_image" {
  default = "data-gp-releng/gpdb-prod-centos-7"
}

variable "etl_disk_type" {
  default = "pd-ssd"
}

variable "etl_disk_size" {
  default = "40"
}

variable "PLATFORM" {
  default = "centos7"
}
