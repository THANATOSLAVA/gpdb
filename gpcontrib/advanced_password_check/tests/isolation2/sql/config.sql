-- start_ignore

\! gpconfig -c shared_preload_libraries -v 'advanced_password_check' > /dev/NULL

-- end_ignore

\! echo $?

-- start_ignore

\! gpstop -raf > /dev/NULL

-- end_ignore
