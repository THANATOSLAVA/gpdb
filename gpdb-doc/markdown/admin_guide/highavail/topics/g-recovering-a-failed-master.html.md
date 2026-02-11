---
title: Recovering a Failed Master 
---

If the primary master fails, the Greenplum Database system is not accessible and WAL replication stops. Use [gpactivatestandby](../../../utility_guide/ref/gpactivatestandby.html) to activate the standby master. Upon activation of the standby master, Greenplum Database reconstructs the master host state at the time of the last successfully committed transaction.

These steps assume a standby master host is configured for the system. See [Enabling Master Mirroring](g-enabling-master-mirroring.html).

## <a id="ki181117"></a>To activate the standby master 

1.  Run the `gpactivatestandby` utility from the standby master host you are activating. For example:

    ```
    $ export PGPORT=5432
    $ gpactivatestandby -d /data/master/gpseg-1
    ```

    Where `-d` specifies the data directory of the master host you are activating.

    After you activate the standby, it becomes the *active* or *primary* master for your Greenplum Database array.

2.  After the utility completes, run `gpstate` with the `-b` option to display a summary of the system status:

    ```
    $ gpstate -b
    ```

    The master instance status should be `Active`. When a standby master is not configured, the command displays `No master standby configured` for the standby master status. If you configured a new standby master, its status is `Passive`.

3.  Optional: If you have not already done so while activating the prior standby master, you can run `gpinitstandby` on the active master host to configure a new standby master.

    > **Important** You must initialize a new standby master to continue providing master mirroring.

    For information about restoring the original master and standby master configuration, see [Restoring Master Mirroring After a Recovery](g-restoring-master-mirroring-after-a-recovery.html).

4.  If you have [gp\_interconnect\_type](../../../ref_guide/config_params/guc-list.html#gp_interconnect_type) set to `proxy`, you must update the [gp\_interconnect\_proxy\_addresses](../../../ref_guide/config_params/guc-list.html#gp_interconnect_proxy_addresses) parameter to reflect the new master and standby master `dbid` values.

    The `gp_interconnect_proxy_addresses` parameter references segments by `dbid` from the [gp\_segment\_configuration](../../../ref_guide/system_catalogs/gp_segment_configuration.html) catalog table. During master failover:

    -   The failed master's `dbid` is removed from `gp_segment_configuration`.
    -   The new standby master \(if initialized with `gpinitstandby`\) is assigned a new `dbid`.

    As a result, the existing `gp_interconnect_proxy_addresses` value becomes invalid because it still references the old `dbid` values. Queries will fail with an error similar to:

    ```
    ERROR:  Failed to setup ic_proxy interconnect
    DETAIL:  `gp_interconnect_proxy_addresses` (...) does not include proxy details for all segments: expected <n>, found <n-1>
    ```

    To update the parameter, query `gp_segment_configuration` to obtain the current `dbid` values for the master and standby master, then regenerate the `gp_interconnect_proxy_addresses` value. If you previously used the `my_setup_ic_proxy()` PL/Python function described in [Configuring Proxies for the Greenplum Interconnect](../../managing/proxy-ic.html), you can re-run it to regenerate the value:

    ```
    SELECT * FROM my_setup_ic_proxy(<delta>, 'update proxy');
    ```

    Alternatively, you can use `gpconfig` to set the updated value manually, then reload the configuration:

    ```
    $ gpconfig --skipvalidation -c gp_interconnect_proxy_addresses -v "'<updated_value>'"
    $ gpstop -u
    ```

    > **Note** You must perform this step after every master failover or failback when using `gp_interconnect_type=proxy`.


-   **[Restoring Master Mirroring After a Recovery](../../highavail/topics/g-restoring-master-mirroring-after-a-recovery.html)**  


**Parent topic:** [Enabling High Availability and Data Consistency Features](../../highavail/topics/g-enabling-high-availability-features.html)

