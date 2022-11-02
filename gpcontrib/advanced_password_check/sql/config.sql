--start_ignore

\! gpconfig -c shared_preload_libraries -v advanced_password_check
\! gpstop -raf

--end_ignore

\!gpconfig --show shared_preload_libraries
