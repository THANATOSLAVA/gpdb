# gp_pitr

The `gp_pitr` module supports implementing Point-in-Time Recovery for Greenplum Database 6. In service of this, it creates a few views and user-defined functions that are called internally.

Below is a list of some of these convenience views and functions:
> **Note** These views and functions themselves do not enable Point-In-Time Recovery but are called internally and are provided here just for reference.

1. [gp_stat_archiver](../system_catalogs/gp_stat_archiver.html)
1. [gp_stat_database_conflicts](../system_catalogs/gp_stat_database_conflicts.html)
1. [pg_control_functions](../system_catalogs/pg_control_functions.html)

The `gp_pitr` module is a Greenplum Database extension.

## <a id="topic_reg"></a>Installing and Registering the Module 

The `gp_pitr` module is installed when you install Greenplum Database. Before you can use the views and functions defined in the module, you must register the `gp_pitr` extension in each database where you want to use the function, using the following command:

```
CREATE EXTENSION gp_pitr;
```
