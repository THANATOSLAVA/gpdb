
# Install Dependencies

- Clone the repo into `~/workspace/gpdb6`

- Install Xcode using the App Store, or with `xcode-select --install`
- Optionally install [Rancher Desktop](https://rancherdesktop.io/) for docker-like commands
- Install [homebrew](https://brew.sh/)
- Install [golang](https://go.dev/doc/install) directly, or use [brew install golang](https://formulae.brew.sh/formula/go)
- Install [pyenv](https://github.com/pyenv/pyenv) and be sure to [install python build dependencies](https://github.com/pyenv/pyenv/wiki#suggested-build-environment)
- Brew install the following formula:

| Dependency                                            | Reason                                                                   |
|-------------------------------------------------------|:-------------------------------------------------------------------------|
| brew install bash make git                            | MacOS versions are very outdated. **Note:** Brew installs make as gmake. |
| brew install coreutils findutils watch pstree gnu-sed | Useful gnu utilities for MacOS                                           |
| brew install libical libzstd openssl pkgconf          | Needed by gpdb                                                           |
| brew install libyaml libevent apr apr-util            | Needed by gpfdist                                                        |
| brew install util-linux                               | Needed by gprecoverseg for 'setsid'                                      |

- Update `~/.zshrc` or similar file:

```zsh
export PATH="/opt/homebrew/opt/coreutils/libexec/gnubin:$PATH"
export PATH="/opt/homebrew/opt/gnu-sed/libexec/gnubin:$PATH"
export PATH="/opt/homebrew/opt/findutils/libexec/gnubin:$PATH"
export PATH="/opt/homebrew/opt/util-linux/bin:$PATH"
export PATH="/opt/homebrew/opt/util-linux/sbin:$PATH"
  
export GOPATH=${HOME}/go
export PATH=$PATH:${GOPATH}/bin
```

- Install CMake

`brew install cmake` will install CMake 4. If this gives issues its because CMake 4 is no longer backwards compatible
with CMake 3 syntax which some Greenplum components like
[gp-greenplum-ml](https://github.gwd.broadcom.net/TNZ/gp-greenplum-ml) use. If this is the case install the latest
[CMake 3](https://cmake.org/download/#older) and add it to PATH in `~/.zshrc` such as:

```zsh
export PATH="/opt/cmake-3.31.8-macos-universal/CMake.app/Contents/bin:$PATH"
```

- Install iproute2mac and symlink `ss`
  - The `net-tools` package on macOS doesn't support `ss` and `ip` by default. As a workaround install `iproute2mac` for
    ip support and create a soft link for ss support.

```zsh 
brew install iproute2mac
sudo ln -s /usr/sbin/netstat /usr/local/bin/ss 
 ```

# Kernel Parameters

_**Note:**_ Since macOS 10.15+ /etc/sysctl.conf is deprecated. Below are several methods to enable kernel parameters on
newer macOS versions. However, most of these settings _might_ not be needed on newer hardware. Consider trying without
at first.

```sh
# GPDB kernel parameters

# Increases soft and hard limit for number of open files
ulimit -n -S 65536
ulimit -n -H 65536

sysctl -w kern.sysv.shmmax=2147483648
sysctl -w kern.sysv.shmmin=1
sysctl -w kern.sysv.shmmni=64
sysctl -w kern.sysv.shmseg=16
sysctl -w kern.sysv.shmall=524288

sysctl -w kern.maxfiles=131072
sysctl -w kern.maxfilesperproc=131072

sysctl -w kern.ipc.maxsockbuf=8388608
sysctl -w net.local.dgram.recvspace=262144
sysctl -w net.local.dgram.maxdgram=16384
sysctl -w net.inet.tcp.msl=60
sysctl -w net.inet.tcp.sendspace=262144
sysctl -w net.inet.tcp.recvspace=262144
```

## Method 1: Add Kernel Parameters to .zprofile

Add the above kernel parameters to `${HOME}/.zprofile` or `${HOME}/.bash_profile` since this is needed for login shells
rather than for _every_ new terminal shell or tab.

## Method 2: Add Kernel Parameters to a Custom Launch Daemon

Since macOS 10.15+ /etc/sysctl.conf is deprecated. It appears the current method is to use a custom launch daemon that
runs at boot time.

- Create `/usr/local/bin/gpdb-set-sysctl.sh` with the above kernel parameters.

- Make the script executable with

```zsh
sudo chmod +x /usr/local/bin/gpdb-set-sysctl.sh
```

- Create the LaunchDaemon plist `sudo vim /Library/LaunchDaemons/com.local.gpdb-set-sysctl.plist` with the following:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" 
        "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.local.sysctl</string>

    <key>ProgramArguments</key>
    <array>
        <string>/usr/local/bin/gpdb-set-sysctl.sh</string>
    </array>

    <key>RunAtLoad</key>
    <true/>

    <key>StandardOutPath</key>
    <string>/var/log/sysctl-boot.out</string>

    <key>StandardErrorPath</key>
    <string>/var/log/sysctl-boot.err</string>
</dict>
</plist>
```

- Set permissions and load it

```zsh
sudo chown root:wheel /Library/LaunchDaemons/com.local.gpdb-set-sysctl.plist
sudo chmod 644 /Library/LaunchDaemons/com.local.gpdb-set-sysctl.plist

sudo launchctl load /Library/LaunchDaemons/com.local.gpdb-set-sysctl.plist
```

# Passwordless SSH

The Greenplum utilities require passwordless ssh to the systems own host. Verify by running `ssh $HOST` which should
succeed with no errors and no password required.

To generate a new localhost ssh key see [Github's generating a new SSH key and adding it to the ssh-agent](https://docs.github.com/en/enterprise-server@3.14/authentication/connecting-to-github-with-ssh/generating-a-new-ssh-key-and-adding-it-to-the-ssh-agent).
Do not add a passphrase. Add `127.0.0.1\t$HOST` where $HOST is the actual hostname to `/etc/hosts`.

## Troubleshooting passwordless ssh

- If the error `ssh: connect to host <> port 22: Connection refused` occurs enable remote login:

```bash

System Settings -> General -> Sharing -> Remote Login
```

- If the hostname does not resolve add the system's hostname name to `/etc/hosts`:
  **_Note:_** Use the actual hostname value since `/etc/hosts` cannot execute shell commands or expand variables.

```bash
echo -e "127.0.0.1\t${HOST}" | sudo tee -a /etc/hosts
```

- If prompted for a password add the ssh key to `authorized_keys`:

```bash
cat ~/.ssh/id_rsa.pub >> ~/.ssh/authorized_keys
```

# Greenplum Python Environment

Below are two ways of creating a python environment for building and running Greenplum. Both leverage pyenv and
first installing python2.

- Install [pyenv](https://github.com/pyenv/pyenv) and be sure to [install python build dependencies](https://github.com/pyenv/pyenv/wiki#suggested-build-environment).
  - For issues see pyenv's [Common build problems](https://github.com/pyenv/pyenv/wiki/Common-build-problems) wiki page.
- Install python2
  - `brew install --force openssl@1.1` needed for building python2.
  - `pyenv install 2.7.18`
    - If there are issues try building with the necessary flags such as `PYTHON_CFLAGS="-I$(brew --prefix bzip2)/include" PYTHON_LDFLAGS="-L$(brew --prefix bzip2)/lib" pyenv install 2.7.18`. 
      Also see pyenv's [Common build problems](https://github.com/pyenv/pyenv/wiki/Common-build-problems) wiki page.
    - This is the latest python2 release. For available python versions to install use `pyenv install -l`.

Note: _After_ fully building GPDB 6X to build with python3 support see the [Building plpython3u with Python 3](#building-plpython3u-with-python-3)
section below.

## Method 1. Global Python Environment

This method creates a global system python environment that Greenplum uses for python2 from pyenv.

- Set the global python environments with `pyenv global 2.7.18 3.11.11`
  - _Note:_ To install python3 use `pyenv install 3.11.11`. Both python2 and python3 are set globally since GPDB6 uses
    plpython3u, and most developers run both GPDB6 and GPDB7 on the same machine.
- _Note:_ To unset the global python environment use `pyenv global system` to revert back to the system python.
  `pyenv global` shows the current global python environments and `pyenv global <pythonVersions>` sets it.
- Ensure python2 is being used and pip is present.
  - `python --version` should return python2 located in `/Users/${USER}/.pyenv/shims`
  - `pip --version` should succeed
- Proceed to the section on installing python dependencies.

## Method 2. Local Python Environment

This method creates a local isolated python environment for Greenplum using python2 from pyenv.

- `cd $HOME/workspace/gpdb6`
- `pyenv local 2.7.18` sets the python for the current local directory
- create a virtual python environment
  - `$HOME/.pyenv/versions/2.7.18/bin/pip install virtualenv`
  - `$HOME/.pyenv/versions/2.7.18/bin/virtualenv venv`
  - `source venv/bin/activate`to activate the virtual python environment each time this version of Greenplum is used.
  - `decactive` to get out of the currently sourced virtual python environment.
  - To permanently remove the environment `rm -rf venv`.

Most people add the following to their ${HOME}/.zshrc based on what version of GPDB they are running:

```zsh
source ${WORKSPACE}/gpdb${GPVERSION}/venv/bin/activate
source $GPHOME/greenplum_path.sh
source gpAux/gpdemo/gpdemo-env.sh
```

## Install Python Dependencies

Source either the global or local Greenplum python environment and install the following Greenplum python dependencies.

**Note:** The commited python dependencies are very outdated and several dependencies will error.

```zsh
source venv/bin/activate
pip install -r python-dependencies.txt
pip install -r python-developer-dependencies.txt
```

The following dependencies seem to work when adding them to a `requirements.txt` and running `pip install -r requirements.txt`

```python
enum34==1.1.6
Jinja2==2.10
logilab-astng==0.20.1
logilab-common==1.4.4
MarkupSafe==1.1.1
mock==1.0.1
parse==1.8.2
parse-type==0.4.2
pexpect==4.4.0
pip==20.3.4
PSI==0.3b2
psutil==6.1.1
ptyprocess==0.5.2
PyYAML==5.3.1
setuptools==36.6.0
six==1.11.0
unittest2==0.5.1
wheel==0.37.1
```

# Compile gp-xerces

[gp-xerces](https://github.gwd.broadcom.net/TNZ/gp-xerces) is a dependency of Orca.
_Note:_ For GPDB 6X don't use the brew installed xerces-c like on 7X. Instead, configure links to `/usr/local/xerces-gpdb6`.

The below steps follow those on [gp-xerces README](https://github.gwd.broadcom.net/TNZ/gp-xerces?tab=readme-ov-file#debug-build), but use a different prefix to keep things isolated and avoid
polluting the system environment.

```zsh
sudo mkdir /usr/local/xerces-gpdb6
sudo chown ${USER}:staff /usr/local/xerces-gpdb6

git clone https://github.gwd.broadcom.net/TNZ/gp-xerces
cd gp-xerces
mkdir -p build.debug && cd build.debug
env CFLAGS="-g" CXXFLAGS="-g" ../configure --prefix=/usr/local/xerces-gpdb6
make -s -j $(nproc) && make install -s -j $(nproc)
```

# Compile

- Create the prefix directory

```zsh
sudo mkdir /usr/local/gpdb6
sudo chown ${USER}:staff /usr/local/gpdb6
```

- Create default log directory for gpservice

```zsh
sudo mkdir -p /var/log/greenplum-6
sudo chown ${USER}:staff /var/log/greenplum-6
```

- Source either the global or local Greenplum python environment
  - For the global environment `python --version` should return python2 located in `/Users/${USER}/.pyenv/shims`. 
  - For the local python environment `source venv/bin/activate` and `python --version` should return python2.

- Configure

  - Point to the installed `/usr/local/xerces-gpdb6`
  - **Note:** Homebrews's libxml2 is a newer version (2.13.8) that causes issues compiling compared to the older default
    macOS version (2.9.13) which succeeds. Use `brew unlink libxml2` to ensure the older default macOS version is used.
    Or update configure to not build libxml by using `--without-libxml`.

```zsh
export GPHOME=/usr/local/gpdb6

./configure --prefix=$GPHOME \
  CFLAGS="-O0" CXXFLAGS="-O0" \
  --enable-debug --enable-cassert --enable-depend \
  --with-python --with-openssl --with-libxml --with-gssapi \
  --without-perl --enable-gpcloud --enable-gpfdist \
  --with-apr-config=$(brew --prefix apr)/bin/apr-1-config \
  --with-libraries="$(brew --prefix zstd)/lib     $(brew --prefix libevent)/lib     $(brew --prefix openssl@3)/lib     $(brew --prefix libyaml)/lib     $(brew --prefix libical)/lib     $(pkg-config --variable libdir /usr/local/xerces-gpdb6/lib/pkgconfig/xerces-c.pc)"     \
   --with-includes="$(brew --prefix zstd)/include $(brew --prefix libevent)/include $(brew --prefix openssl@3)/include $(brew --prefix libyaml)/include $(brew --prefix libical)/include $(pkg-config --variable includedir /usr/local/xerces-gpdb6/lib/pkgconfig/xerces-c.pc)"
```

- Make

```zsh
make PKG_CONFIG_PATH="$(brew --prefix icu4c)/lib/pkgconfig:$PKG_CONFIG_PATH" -s -j $(nproc)
make PKG_CONFIG_PATH="$(brew --prefix icu4c)/lib/pkgconfig:$PKG_CONFIG_PATH" -s -j $(nproc) install
```

NOTE:
 - Run configure with `--without-ical` to not build pg_rrule and avoid needing to specify a custom PKG_CONFIG_PATH.
   To build with ical and pg_rrule specify a custom PKG_CONFIG_PATH containing icu4c since the pg_rrule module appears
   to use pkg-config directly in its Makefile which ignores the standard configure flags like `--with-libraries` and
   `--with-includes` which set LDFLAGS for the main build. See [#1210](https://github.gwd.broadcom.net/TNZ/gp-gpdb/pull/1210#issuecomment-1347319).
 - Homebrews's libxml2 is a newer version (2.13.8) that causes compile issues than the older default macOS
   version (2.9.13). You may need to brew unlink libxml2 to ensure the older default macOS version is used. Or update
   configure to not build libxml using --without-libxml.

# Using Greenplum Python with SSH

Allow ssh to the system's own host to use the Greenplum python environment previously setup containing the installed
GPDB pip dependencies. Greenplum won't work if a different python is used since it can't find the necessary
pip dependencies.

When ssh'ing the default PATH is quite simplistic and not the full one normally used. This is a fairly complicated and
nuanced topic which is not covered here. Test it by running the following ssh command similar to what the
Greenplum utilities run and see the PATH and if the Greenplum python is present.

In a new shell `source /usr/local/gpdb6/greenplum_path.sh` and run:

```zsh
ssh -o StrictHostKeyChecking=no ${HOST} '. /usr/local/gpdb6/greenplum_path.sh;  echo -e "\nPATH=$PATH";  echo -e "\nwhich python=$(which python);\n";  /usr/bin/env python --version;  /usr/bin/env python -c "import psutil;";'
```

Without configuring any of the below methods the PATH will likely just be `PATH=/usr/local/gpdb6/bin:/usr/bin:/bin:/usr/sbin:/sbin`.

Below are some methods with various tradeoffs on adding the Greenplum python environment to PATH when ssh'ing. These 
methods depend on the global or local Greenplum python environment.

## Method 1: Export PATH with .zshenv

### Method 1: If Using a Global Python Environment

Add the following to `$HOME/.zshenv` which exports the PATH on all instances of a zsh shell such as when ssh'ing.

```zsh
# For GPDB export the global pyenv python location for ssh'ing.
export PATH=/Users/${USER}/.pyenv/shims:$PATH
```

### Method 1: If Using a Local Python Environment

Add the following to `$HOME/.zshenv` which exports the PATH on all instances of a zsh shell such as when ssh'ing.

```zsh
# For GPDB6 export the local Greenplum python virtual environment for ssh'ing.
export PATH=/Users/${USER}/workspace/gpdb6/venv/bin:$PATH
```

## Method 2: Activate Python Environment with greenplum_path.sh  

This method is cleaner and does not affect the running ssh processes, but the line will need to be added if
greenplum_path.sh is rebuilt. This is not needed if commits [e5512def](https://github.gwd.broadcom.net/TNZ/gp-gpdb/commit/e5512def52615f7b82df6f1815844f7438f13b11)
and [66f4f539](https://github.gwd.broadcom.net/TNZ/gp-gpdb/commit/66f4f53986aadf02eb484ae1c0301d5d88f2b70f) are backported. As this allows greenplum_path.sh to load external environments from 
`$GPHOME/etc/environment.d/`. One creates `/usr/local/gpdb6/etc/environment.d/10-python.conf`containing 
`source /Users/${USER}/workspace/gpdb6/venv/bin/activate`. This allows the Greenplum python environment to be
sourced when greenplum_path.sh is sourced which occurs when the utilities use ssh.

### Method 2: If Using a Global Python Environment

Nothing extra is needed when using the pyenv global python environment. However, the location to the global
Greenplum python environment in `/Users/${USER}/.pyenv/shims` still needs to be "exported" in the PATH when ssh'ing.
This can be done using Method 1 or 3.

### Method 2: If Using a Local Python Environment

Add `source /Users/${USER}/workspace/gpdb6/venv/bin/activate` to the bottom of `$GPHOME/greenplum_path.sh`. This will 
allow the Greenplum python environment to be sourced when greenplum_path.sh is sourced.

## Method 3: Export PATH with ~/.ssh/environment start_agent Script

This method will work even if greenplum_path.sh is removed or rebuilt. However, it does affect the running ssh processes
and global python. Basically, the `${SSH_ENV}` file is sourced on every login shell. The below script ensures $PATH is set
containing the correct global Greenplum python during ssh. Therefore, ensure the correct Greenplum python is in PATH,
or edit the below script to set up Greenplum python correctly.

### Method 3: If Using a Global Python Environment

Ensure `/Users/${USER}/.pyenv/shims` is in PATH and use the below script where the critical line is setting $PATH in
the ssh environment:

```zsh
echo "PATH=$PATH" >> ${SSH_ENV}
```

### Method 3: If Using a Local Python Environment

Use the below script, but update critical line to ensure the local Greenplum python environment is in PATH:

```zsh
echo "PATH=/Users/${USER}/workspace/gpdb6/venv/bin:$PATH" >> ${SSH_ENV}
```

### Method 3:  ~/.ssh/environment start_agent Script

Add the following to `${HOME}/.zprofile` or `${HOME}/.bash_profile` since this is needed for login shells rather
than for _every_ new terminal shell or tab. Modify the below contents accordingly depending on the profile used. 
```zsh
# Allow ssh to use the version of python in path, not the system python
# BEGIN SSH agent
# from http://stackoverflow.com/questions/18880024/start-ssh-agent-on-login/18915067#18915067
SSH_ENV="$HOME/.ssh/environment"
# Refresh the PATH per new session
sed -i .bak '/^PATH/d' ${SSH_ENV}
echo "PATH=$PATH" >> ${SSH_ENV}

function start_agent {
    echo "Initialising new SSH agent..."
    /usr/bin/ssh-agent | sed 's/^echo/#echo/' > "${SSH_ENV}"
    echo succeeded
    chmod 600 "${SSH_ENV}"
    source "${SSH_ENV}" > /dev/null
    /usr/bin/ssh-add;
}

# Source SSH settings, if applicable
if [ -f "${SSH_ENV}" ]; then
    . "${SSH_ENV}" > /dev/null
    ps -ef | grep ${SSH_AGENT_PID} 2>/dev/null | grep ssh-agent$ > /dev/null || {
        start_agent;
    }
else
    start_agent;
fi

[ -f ~/.zshrc ] && source ~/.zshrc
# END SSH AGENT
```

For any issues try adding the following to `/etc/ssh/sshd_config`:

```zsh
# Allow ssh to use the version of python in path, not the system python
PermitUserEnvironment yes
```

Ensure no config errors with `sudo sshd -t` where no output indicates no errors. Restart sshd for the changes to take effect:

```zsh
sudo launchctl stop com.openssh.sshd
sudo launchctl start com.openssh.sshd
```

## Verify SSH Uses Greenplum Python Environment

Verify ssh is using the Greenplum python environment using the similar command to what the Greenplum utilities use.
In a new shell `source /usr/local/gpdb6/greenplum_path.sh` and run:

```zsh
ssh -o StrictHostKeyChecking=no ${HOST} '. /usr/local/gpdb6/greenplum_path.sh;  echo -e "\nPATH=$PATH";  echo -e "\nwhich python=$(which python);\n";  /usr/bin/env python --version;  /usr/bin/env python -c "import psutil;";'
```

# Demo Cluster

Make a demo cluster and source the demo cluster environment with:

```bash
make create-demo-cluster
source gpAux/gpdemo/gpdemo-env.sh
```

# Building plpython3u with Python 3

See https://github.gwd.broadcom.net/TNZ/gp-gpdb/blob/6X_STABLE/src/pl/plpython/README.md
