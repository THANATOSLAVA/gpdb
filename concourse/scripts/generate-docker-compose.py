from yaml import SafeDumper
import yaml
import sys

# USAGE:
#   generate-docker-compose.py -n <num of hosts> -v <directory-name:/mounted-path> -b <base directory>
#
#   Note:
#       It is possible to give multiple -v options.
#       -v foo:/foo -v bar:/var -b /base/directory
#   The command above will assume that foo will in the directory /base/directory.
#   /base/directory/foo will be mapped/mounted as /foo in docker.
#   /base/directory/bar will be mapped/mounted as /var in docker.

# Sample output of a docker compose
"""
version: '3.8'

services:
  cdw:
    container_name: cdw
    image: gpdb6-multinode-cluster/gpdb-systemd-image
    privileged: true
    cgroup: host
    restart: always
    hostname: cdw
    tty: true
    networks:
      - the-network
    volumes:
      - /sys/fs/cgroup:/sys/fs/cgroup:rw
      - gpdb-src-volume:/gpdb_src
      - gpdb-scripts-volume:/gpdb-scripts
      - gpdb-rpm-volume:/gpdb-rpm
      - bin_gpdb-volume:/bin_gpdb

  sdw1:
    container_name: sdw1
    hostname: sdw1
    image: gpdb6-multinode-cluster/gpdb-systemd-image
    privileged: true
    cgroup: host
    restart: always
    tty: true
    networks:
      - the-network
    volumes:
      - /sys/fs/cgroup:/sys/fs/cgroup:rw
      - gpdb-src-volume:/gpdb_src
      - gpdb-scripts-volume:/gpdb-scripts
      - gpdb-rpm-volume:/gpdb-rpm
      - bin_gpdb-volume:/bin_gpdb

  sdw2:
    container_name: sdw2
    hostname: sdw2
    image: gpdb6-multinode-cluster/gpdb-systemd-image
    privileged: true
    cgroup: host
    restart: always
    tty: true
    networks:
      - the-network
    volumes:
      - /sys/fs/cgroup:/sys/fs/cgroup:rw
      - gpdb-src-volume:/gpdb_src
      - gpdb-scripts-volume:/gpdb-scripts
      - gpdb-rpm-volume:/gpdb-rpm
      - bin_gpdb-volume:/bin_gpdb


networks:
  the-network:

volumes:
  gpdb-src-volume:
    driver_opts:
      o: bind
      type: none
      device: ${GPDB6_SRC}

  gpdb-scripts-volume:
    driver_opts:
      o: bind
      type: none
      device: ${GPDB6_SRC:?err}/tools/gpdb6-docker-compose-systemd/scripts

  gpdb-rpm-volume:
    driver_opts:
      o: bind
      type: none
      device: ${GPDB_RPM:-/tmp}

  bin_gpdb-volume:
    driver_opts:
      o: bind
      type: none
      device: ${BIN_GPDB:-bin_gpdb}
"""

import argparse
parser=argparse.ArgumentParser()
parser.add_argument('-n','--num-nodes',nargs=1,default=0,type=int)
parser.add_argument('-v','--add-volume',action='append',nargs=1)

args = parser.parse_args()
add_volumes = []
if args.add_volume:
    add_volumes = sum(args.add_volume, [])

if args.num_nodes == 0:
    print ("""
Please input the desired number of hosts
Sample:
    generate-docker-compose.py 3
    """)
    sys.exit(1)

node = {
        "cdw": {
            "container_name": "cdw",
            "image": "gpdb6-multinode-cluster/gpdb-systemd-image",
            "privileged": "true",
            "cgroup": "host",
            "restart": "always",
            "hostname": "cdw",
            "tty": "true",
            "networks": ["the-network"],
            "volumes": ["/sys/fs/cgroup:/sys/fs/cgroup:rw", "gpdb-src-volume:/gpdb_src", "gpdb-scripts-volume:/gpdb-scripts", "gpdb-rpm-volume:/gpdb-rpm", "bin_gpdb-volume:/bin_gpdb"]
            }
}

gpdb_scripts_volume = {
        "driver_opts": {
            "o": "bind",
            "type": "none",
            "device": "${GPDB6_SRC:?err}/tools/gpdb6-docker-compose-systemd/scripts"
            }
        }

gpdb_rpm_volume = {
        "driver_opts": {
            "o": "bind",
            "type": "none",
            "device": "${GPDB_RPM:-/tmp}"
            }
        }

bin_gpdb_volume = {
        "driver_opts":{
            "o": "bind",
            "type": "none",
            "device": "${BIN_GPDB:-bin_gpdb}"
            }
        }

_volumes = {
        "gpdb-src-volume": {
            "driver_opts": {
                "o": "bind",
                "type": "none",
                "device": "${GPDB6_SRC}"
                }
            },
        "gpdb-scripts-volume": gpdb_scripts_volume,
        "gpdb-rpm-volume": gpdb_rpm_volume,
        "bin_gpdb-volume": bin_gpdb_volume
        }

def append_volume(_volumes, add_volumes):
    for i in add_volumes:
        name, _ =  i.split(':')
        _volumes[name] = {
                "driver_opts": {
                    "o": "bind",
                    "type": "none",
                    "device": "${BASE_DIR:?err}/"f"{name}"
                    }
                }

    return _volumes


def generate_services(num_nodes, add_volumes):
    """
      cdw:
        container_name: cdw
        image: gpdb6-multinode-cluster/gpdb-systemd-image
        privileged: true
        cgroup: host
        restart: always
        hostname: cdw
        tty: true
        networks:
          - the-network
        volumes:
          - /sys/fs/cgroup:/sys/fs/cgroup:rw
          - gpdb-src-volume:/gpdb_src
          - gpdb-scripts-volume:/gpdb-scripts
          - gpdb-rpm-volume:/gpdb-rpm
          - bin_gpdb-volume:/bin_gpdb
    """

    default_volumes = ["/sys/fs/cgroup:/sys/fs/cgroup:rw", "gpdb-src-volume:/gpdb_src", "gpdb-scripts-volume:/gpdb-scripts", "gpdb-rpm-volume:/gpdb-rpm", "bin_gpdb-volume:/bin_gpdb"]
    default_volumes.extend(add_volumes)

    service_nodes = {}
    for x in range(num_nodes):
        if x == 0:
            hostname = 'cdw'
        else:
            hostname = 'sdw' + str(x)

        service_nodes[hostname] = {
                "container_name": hostname,
                "image": "gpdb6-multinode-cluster/gpdb-systemd-image",
                "privileged": "true",
                "cgroup": "host",
                "restart": "always",
                "hostname": hostname,
                "tty": "true",
                "networks": ["the-network"],
                "volumes": default_volumes
                }

    return service_nodes


# Force None to be empty in yaml
# networks:
#   the-network:
SafeDumper.add_representer(
    type(None),
    lambda dumper, value: dumper.represent_scalar(u'tag:yaml.org,2002:null', '')
)

docker_yaml_object = {
    "version": '3.8',
    "services": generate_services(args.num_nodes[0], add_volumes),
    "networks": {"the-network": None},
    "volumes": append_volume(_volumes, add_volumes)
}

print(yaml.safe_dump(docker_yaml_object, sort_keys=False))
