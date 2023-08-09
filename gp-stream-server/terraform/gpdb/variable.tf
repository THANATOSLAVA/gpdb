variable "name_prefix" {}

variable "custom_ssh_key" {
  default = ""
}

variable "subnet_name" {}

variable "master_machine_type" {
  default = "n1-standard-2"
}

variable "master_disk_image" {
  default = "data-gp-releng/gpdb-prod-centos-7"
}

variable "master_disk_type" {
  default = "pd-ssd"
}

variable "master_disk_size" {
  default = "20"
}

variable "segment_machine_type" {
  default = "n1-standard-8"
}

variable "segment_disk_image" {
  default = "data-gp-releng/gpdb-prod-centos-7"
}

variable "segment_disk_type" {
  default = "pd-ssd"
}

variable "segment_disk_size" {
  default = "50"
}

variable "segment_hosts" {
}
