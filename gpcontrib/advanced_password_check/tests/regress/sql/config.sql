--start_ignore

\! gpconfig -c shared_preload_libraries -v advanced_password_check
\! gpstop -raf

\!gpconfig --show shared_preload_libraries

--end_ignore
