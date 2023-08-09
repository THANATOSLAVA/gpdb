resource "tls_private_key" "keypair_gen" {
  algorithm = "RSA"
  rsa_bits  = 4096
}

locals {
  ssh-key = "${replace((var.custom_ssh_key != "" ? file("${var.custom_ssh_key != "" ? "${var.custom_ssh_key}.pub" : "/dev/null"}") : tls_private_key.keypair_gen.public_key_openssh), "\n", "")} gp-toolsmiths@pivotal.io"
}

locals {
  default_image_user = "gpadmin"
}

resource "google_compute_instance" "etl" {
  name                      = "${var.name_prefix}etl"
  allow_stopping_for_update = "true"
  machine_type              = "${var.etl_machine_type}"

  boot_disk {
    initialize_params {
      image = "${var.etl_disk_image}"
      type  = "${var.etl_disk_type}"
      size  = "${var.etl_disk_size}"
    }
  }

  metadata {
    block-project-ssh-keys = "true"
    ssh-keys               = "${local.default_image_user}:${local.ssh-key}"
  }

  network_interface {
    subnetwork = "${var.subnet_name}"

    access_config {}
  }

  service_account {
    scopes = ["storage-ro"]
  }
}

output "etl-ip" {
  value = "${google_compute_instance.etl.network_interface.0.access_config.0.nat_ip}"
}