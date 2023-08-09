variable "name_prefix" {
}

variable "custom_ssh_key" {
  default = ""
}

variable "subnet_name" {
}

variable "kafka_machine_type" {
  default = "n1-standard-8"
}

variable "kafka_disk_image" {
  default = "data-gp-releng/gpdb-prod-ubuntu-2004"
}

variable "kafka_disk_type" {
  default = "pd-ssd"
}

variable "kafka_disk_size" {
  default = "150"
}
