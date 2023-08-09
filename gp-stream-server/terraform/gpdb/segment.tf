resource "google_compute_instance" "segments" {
  count        = "${var.segment_hosts}"
  name         = "${var.name_prefix}sdw${count.index}"
  machine_type = "${var.segment_machine_type}"

  boot_disk {
    initialize_params {
      image = "${var.segment_disk_image}"
      type  = "${var.segment_disk_type}"
      size  = "${var.segment_disk_size}"
    }
  }

  metadata {
    block-project-ssh-keys = "true"
    ssh-keys               = "${local.default_image_user}:${local.ssh-key}"
  }

  scratch_disk {
      interface = "NVME"
  }
  network_interface {
    subnetwork = "${var.subnet_name}"
  }
}
output "sdw-host-list" {
  value = ["${google_compute_instance.segments.*.id}"]
}
output "sdw-ip-list" {
  value = ["${google_compute_instance.segments.*.network_interface.0.network_ip}"]
}