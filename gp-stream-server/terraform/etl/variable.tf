variable "name_prefix" {}

variable "subnet_name" {}

variable "etl_machine_type" {
  default = "n1-highcpu-2"
}

variable "etl_disk_image" {
  default = "centos-cloud/centos-7"
}

variable "etl_disk_type" {
  default = "pd-ssd"
}

variable "etl_disk_size" {
  default = "40"
}
