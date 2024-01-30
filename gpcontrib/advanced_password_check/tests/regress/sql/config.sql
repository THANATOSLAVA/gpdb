--start_ignore

\! gpconfig -c shared_preload_libraries -v advanced_password_check
\! gpstop -r -a -f

\! gpconfig -s shared_preload_libraries

--end_ignore
