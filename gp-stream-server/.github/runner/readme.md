# Maintaining self-hosted runners

## OS details
Currently. the runners are running rock8. 

## Maintenance

### Cleanup script
`cleanup.sh` contains a cleanup script that runs before any run which clears its home directory., 

This script can be invoked before every run by setting the job hook `ACTIONS_RUNNER_HOOK_JOB_STARTED`
This can be added to the environment file `.env` in the actions-runner directory.



### SSH config
Example ssh config for maintaining runners:


```shell
cat ~/.ssh/config

Host gpss-runner-1
  Hostname 10.121.171.200
  user gh-runner

Host gpss-runner-2
  Hostname 10.121.171.182
  user gh-runner

Host gpss-runner-3
  Hostname 10.121.171.185
  user gh-runner

.
.
.

```

Copy cleanup  script to all runners. 
```shell
for i in {1..8}; do scp cleanup.sh gpss-runner-$i:~/cleanup.sh; done

for i in {1..8}; do scp .env gpss-runner-$i:/home/gh-runner/actions-runner/; done


# Manual cleanup
for i in {1..8}; do ssh gpss-runner-$i 'sudo rm -rf /home/gh-runner/actions-runner/_work/* ; echo done'; done
```



### Docker cleanup script
Due to the high amount of docker containers and images created, the runner may run out of disk space. 

Since these are temporary, these can be cleaned up without any issues. 

 
Example cron for cleanup:
```shell
[gh-runner@localhost ~]$ cat /etc/cron.daily/docker-cleanup
#!/bin/sh
docker system prune -a --volumes -f
EXITVALUE=$?
exit $EXITVALUE
```



## Extending partitions
Sometimes a runner VM on vsphere may be provisioned with a larger disk space, but the OS may not see it till the partition is extended.

```shell
[gh-runner@localhost ~]$ df -h
Filesystem           Size  Used Avail Use% Mounted on
/dev/mapper/rl-root   35G   11G   25G  30% /
```

Run the below commands to resize the runner

```shell
sudo yum install cloud-utils-growpart -y
sudo growpart /dev/sda 3
sudo pvresize /dev/sda3
sudo lvextend -r -l +100%FREE /dev/rl/root
```

New space will be now recognized
```
sudo df -h
Filesystem           Size  Used Avail Use% Mounted on
/dev/mapper/rl-root  195G   12G  184G   6% /
```

