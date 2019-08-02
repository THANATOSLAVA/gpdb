variable "name_prefix" {}

variable "subnet_name" {}

variable "master_machine_type" {
  default = "n1-standard-2"
}

variable "master_disk_image" {
  default = "centos-cloud/centos-7"
}

variable "master_disk_type" {
  default = "pd-ssd"
}

variable "master_disk_size" {
  default = "40"
}

variable "segment_machine_type" {
  default = "n1-standard-8"
}

variable "segment_disk_image" {
  default = "centos-cloud/centos-7"
}

variable "segment_disk_type" {
  default = "pd-ssd"
}

variable "segment_disk_size" {
  default = "40"
}

variable "segment_hosts" {
}
