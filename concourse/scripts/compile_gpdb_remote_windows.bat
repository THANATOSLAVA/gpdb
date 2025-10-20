@call "C:\Program Files (x86)\Microsoft Visual Studio\2022\Community\VC\Auxiliary\Build\vcvars64"
@echo on
cd %WORK_DIR%\gpdb_src\src\tools\msvc
echo our $config = {gss =^> 'C:/dep', openssl =^> 'C:/dep', zlib =^> 'C:/dep'}; >config.pl

perl build.pl client
perl install.pl %WORK_DIR%\greenplum-db-devel client

REM build gpfdist
cd %WORK_DIR%\gpdb_src\src\bin\gpfdist
mkdir build
cd build
cmake -DCMAKE_PREFIX_PATH:PATH=C:\dep -DCMAKE_INSTALL_PREFIX:PATH=%WORK_DIR%\greenplum-db-devel -G "Visual Studio 17 2022" -A x64 ..
cmake --build . --config Release --target ALL_BUILD
cmake --build . --config Release --target INSTALL

REM build pygresql
cd %WORK_DIR%\gpdb_src\gpMgmt\bin\pythonSrc\PyGreSQL-4.0
mkdir build
cd build
cmake -DCMAKE_PREFIX_PATH=%WORK_DIR%\greenplum-db-devel -DCMAKE_INSTALL_PREFIX:PATH=%WORK_DIR%\greenplum-db-devel -G "Visual Studio 17 2022" -A x64 ..
cmake --build . --config Release --target ALL_BUILD
cmake --build . --config Release --target INSTALL

REM create msi package
mkdir %WORK_DIR%\greenplum-db-devel\lib\python\
mv %WORK_DIR%\gpdb_src\gpAux\client\greenplum-python\greenplumpython %WORK_DIR%\greenplum-db-devel\lib\python\
cd %WORK_DIR%\gpdb_src\gpAux\client\install\src\windows\
@call CopyDependencies.bat C:\dep %WORK_DIR%\greenplum-db-devel
@call CreatePackage.bat %WORK_DIR%\greenplum-db-devel %GPDB_VERSION%

move *.msi %WORK_DIR%

REM build window pipe client
cd %WORK_DIR%\gpdb_src\src\bin\gpfdist\wintest\
cl pipe_win10.cpp
move *.exe %WORK_DIR%
