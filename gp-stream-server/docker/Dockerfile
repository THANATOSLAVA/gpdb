FROM pivotaldata/gpdb6-centos7-build:latest

COPY ssh-config source_me.sh gpdb.release.tar.gz go1.12.7.linux-amd64.tar.gz confluent-oss-5.0.1-2.11.tar.gz /tmp/
RUN tar -C /usr/local -xzf /tmp/confluent-oss-5.0.1-2.11.tar.gz && \
	tar -C / -xzf /tmp/gpdb.release.tar.gz && \
	mv /gpdb_release /gpdb_src && \
	rm /tmp/gpdb.release.tar.gz && \
	rm /tmp/confluent-oss-5.0.1-2.11.tar.gz && \
	yum install -y vim && \
	yum install -y openssh-server && \
	yum install -y net-tools && \
	yum install -y librdkafka-devel && \
	source /opt/gcc_env.sh && \
	./gpdb_src/concourse/scripts/setup_gpadmin_user.bash && \
	sed -i "s/sudo//g" /gpdb_src/README.CentOS.bash && \
	cd /gpdb_src && \
	./README.CentOS.bash && \
	yum clean all && \
	mv /tmp/ssh-config /home/gpadmin/.ssh/config && \
	chmod 600 /home/gpadmin/.ssh/config && \
	chown gpadmin:gpadmin /home/gpadmin/.ssh/config && \
	mv /home/gpadmin/.ssh/config /home/gpadmin/.ssh/config.off && \
	chown -R gpadmin:gpadmin /gpdb_src && \
	tar -C /usr/local -xzf /tmp/go1.12.7.linux-amd64.tar.gz && \
	rm /tmp/go1.12.7.linux-amd64.tar.gz

USER gpadmin
WORKDIR ./gpdb_src
RUN ./configure --prefix=/home/gpadmin/gpdb --disable-orca && \
	make &&\
	make install

# if you want to build a image that can pull private library from github,
# prepare a ssh private key named ssh-private-key in this directory, and the twinborn public key must be authorized in your github account first
# uncomment below lines and rebuild

#USER root
#COPY ssh-private-key /tmp
#RUN mv /tmp/ssh-private-key /home/gpadmin/.ssh/id_rsa.github && \
#	mv /home/gpadmin/.ssh/config.off /home/gpadmin/.ssh/config && \
#	chown gpadmin:gpadmin /home/gpadmin/.ssh/id_rsa.github && \
#	chmod 400 /home/gpadmin/.ssh/id_rsa.github
#USER gpadmin
#RUN git config --global url."git@github.com:".insteadOf "https://github.com/" && \
#	export PATH=$PATH:/usr/local/go/bin && \
#	ssh-keygen -y -f /home/gpadmin/.ssh/id_rsa.github > /home/gpadmin/.ssh/id_rsa.github.pub && \
#	ssh-keyscan github.com >> /home/gpadmin/.ssh/known_hosts && \
#	go get -u -v github.com/pivotal/gp-stream-server; exit 0

USER root
WORKDIR /

############## start gpdb cluster
# root /usr/sbin/sshd
# su gpadmin
# source /tmp/source_me.sh
# cd /make cluster
#source gpdemo-env.sh
#createdb
############## start gpdb cluster
