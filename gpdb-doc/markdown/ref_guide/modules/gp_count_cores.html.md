---
title: gp_count_cores 
---

The following views can be used to count the number of Cores in use by a single Tanzu Greenplum Database cluster. `Core` is a unit of measurement dependent on the environment containing the Greenplum Database cluster. For example, in a physical computing environment, a Core is a single, physical computational unit of the Processor. In a virtual computing environment, a single, physical computational unit may be presented as one or more vCPUs which are measured as Cores. For more information about definitions of terms pertaining to Broadcom software, such as Core, see [Broadcom Software Offerings — Agreements and Resources](https://www.broadcom.com/company/legal/licensing).

The `gp_count_cores` module is a Greenplum Database extension.

## <a id="topic_reg"></a>Installing and Registering the Module 

The `gp_count_cores` module is installed when you install Greenplum Database. Before you can use the aggregate function defined in the module, you must register the `gp_count_cores` extension in each database where you want to use the function:

```
CREATE EXTENSION gp_count_cores;
```

For more information, see [Installing Additional Supplied Modules](../../install_guide/install_modules.html).

## <a id="topic_use"></a>Using the Module 

The `gp_count_cores` function has the following views:

### The gp_num_cores View

The `gp_num_cores` view returns the total number of all Cores in the running Greenplum cluster. This includes the Cores of Servers containing either Greenplum Primary Segments or the Greenplum Coordinator. 

|Column|Type|Description|
|------|------|---------|
|n_cores|numeric|The total number of cores in the running Greenplum cluster including the coordinator.|


### The gp_num_cores_segments View

The `gp_num_cores_segments` view returns the total number of Cores in the running Greenplum cluster, excluding the Cores of Servers containing the Greenplum Coordinator.

|Column|Type|Description|
|------|------|---------|
|n_cores|numeric|The total number of cores in the running Greenplum cluster excluding the coordinator.|


### The gp_num_cores_per_host View

The `gp_num_cores_per_host` view returns the number of Cores per Server containing either Greenplum Primary Segments or the Greenplum Coordinator. Each row returned represents a different Server.

|Column|Type|Description|
|------|------|---------|
|hostname|text|The name of the host.|
|n_cores|bigint|The total number of cores on this host.|


