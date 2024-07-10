---
title: Procedural Language, Machine Learning, and Geospatial Extensions 
---

*Optional.* Use the Greenplum package manager \(`gppkg`\) to install Greenplum Database extensions such as PL/Java, PL/R, PostGIS, and MADlib, along with their dependencies, across an entire cluster. The package manager also integrates with existing scripts so that any packages are automatically installed on any new hosts introduced into the system following cluster expansion or segment host recovery.

See [gppkg](../utility_guide/ref/gppkg.html) for more information, including usage.

Extension packages can be downloaded from [Broadcom Support Portal](https://support.broadcom.com/group/ecx/productdownloads?subfamily=VMware%20Tanzu%20Greenplum%C2%AE) under the desired Greemplum release. The extension documentation in the *[Greenplum Database Reference Guide](../ref_guide/ref_guide.html)* contains information about installing extension packages and using extensions.

>**Note** For more information about download prerequisites, troubleshooting, and instructions, see [Download Broadcom products and software](https://knowledge.broadcom.com/external/article?articleNumber=142814).

-   [Greenplum PL/R Language Extension](../analytics/pl_r.html)
-   [Greenplum PL/Java Language Extension](../analytics/pl_java.html)
-   [Greenplum MADlib Extension for Analytics](../analytics/madlib.html)
-   [Greenplum PostGIS Extension](../analytics/postGIS.html)

> **Important** If you intend to use an extension package with Greenplum Database 6 you must install and use a Greenplum Database extension package \(gppkg files and contrib modules\) that is built for Greenplum Database 6. Any custom modules that were used with earlier versions must be rebuilt for use with Greenplum Database 6.

**Parent topic:** [Installing Optional Extensions \(VMware Greenplum\)](data_sci_pkgs.html)
