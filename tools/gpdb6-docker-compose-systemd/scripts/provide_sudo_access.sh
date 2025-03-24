# give sudo access
while read host; do
    docker exec ${host} sh -c 'echo "gpadmin ALL=(ALL) NOPASSWD: ALL" >> /etc/sudoers'
done  </tmp/allhosts
