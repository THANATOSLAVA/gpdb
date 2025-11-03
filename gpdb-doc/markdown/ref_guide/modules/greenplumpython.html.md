# Greenplum Library for Python

## <a id="topic_requirements"></a>Requirements

The Greenplum Library for Python supports the RedHat Enterprise Linux (RHEL) 8,  9, and Windows platforms.

The Greenplum Library for Python requires Python 3.9. Before installing, ensure that Python 3.9 is properly installed on your system.

### <a id="install_client_package"></a>Installing the Client

#### <a id="install_client_package_rhel"></a>Installing Greenplum Library for Python on RHEL Platforms

On the client side, such as on our laptop or workstation, install the client package:

```
$ dnf install -y greenplum-db-clients-<version>.rpm
$ cd /usr/local/greenplum-db-clients && source greenplum_clients_path.sh
$ python3.9
>>> import greenplumpython
```

#### <a id="install_client_package_win"></a> Installing Greenplum Library for Python on the Windows Platform

Run the `greenplum-clients-x86.msi` installer to install Greenplum clients on Windows. The Greenplum Library for Python will be installed automatically.

By default, the Greenplum Library for Python is installed to `C:\Program Files\Greenplum\greenplum-clients\lib\python\greenplumpython`.

### <a id="install_wheel_package"></a> Installing the Wheel Package

#### <a id="install_wheel_package_rhel"></a> Installing the Wheel Package on RHEL Platforms

It can also be installed using the `pip` command. The wheel package only supports Python3.9.

```
$ cd /usr/local/greenplum-db-clients
$ python3.9 -m pip install greenplum_python-<version>-py3-none-any.whl
```

#### <a id="install_wheel_package_win"></a> Installing the Wheel Package on Windows Platform

To install the Wheel package on Windows platforms:

```
cd C:\Program Files\Greenplum\greenplum-clients
python3.9 -m pip install greenplum_python-<version>-py3-none-any.whl
```

## <a id="getting_started"></a>Getting Started

To get started, you must have a database with the permission to access it.

After establishing a connection to the database, you can create `DataFrame` objects and configure them.

### <a id="creating_functions"></a> Creating Functions

Although you can use existing database functions to manipulate DataFrames, they may not always meet the specific requirements, in which case you need to create new UDFs.

To create a UDF, you must install the PL/Python package on server and enable it in database with SQL:

```
CREATE EXTENSION plpython3u;
```

Here are a few important points to consider when working with PL/Python:

- Using the `plpython3u` extension requires SUPERUSER privileges, which may raise security concerns. This limitation will be removed soon with the introduction of PL/Container support.
- Python 3.x must be installed on the server, and it’s recommended that the server’s Python version is the same as or newer than the client’s. This ensures full compatibility when writing UDFs.

With the setup complete, you’re now ready to begin the tutorial and see how GreenplumPython stacks up against SQL.

For more advanced capabilities, see the **Requirements on Server for Advanced Features**.


## <a id="requirements_on_server_for_advanced_features"></a>Requirements on Server for Advanced Features

### <a id="using_non_built_in_modules_in_udf"></a>Using External (Non-Built-in) Modules in UDFs

Modules installed in the server’s `sys.path` are available for use within a UDF. It’s recommended to create and use a dedicated virtual environment on the server for UDFs. One way to do this is by activating the environment before starting the database server. For example, in PostgreSQL:

```
python3 -m venv /path/to/venv
source /path/to/venv/bin/activate
pg_ctl start
```

This ensures that UDFs running on the PostgreSQL server use only the packages installed in the new virtual environment, preventing any interference with the system environment and keeping it clean.


### <id id="defining_classes_and_functions_outside_udfs"></a>Defining Classes and Functions Outside UDFs

If available, GreenplumPython uses the **dill** pickler to serialize and deserialize UDFs. A pickler like **dill** simplifies UDF development and maintenance by allowing references to external functions or classes defined outside the UDF, eliminating the need to duplicate code. To use **dill**, you need to:


- The Python minor version on the client matches the one on the server.
- The dill version on the server is equal to or newer than the one on the client, following dill’s backward compatibility guidelines

With the setups from

- Using Non-Builtin Modules in a UDF

- Defining Classes and Functions Outside UDFs

You’re now ready to move on to the tutorial on performing Machine Learning (ML) within the database using UDFs.


### <a id="creating_and_searching_embeddings"></a>Creating and Searching Embeddings (Experimental)

Embeddings allow us to search unstructured data—such as text or images—based on **semantic similarity**.

To create and query embeddings, you’ll need everything listed in the [Requirements](#topic_requirements) section, along with the **sentence-transformers** package installed in the server’s Python environment.

Refer to the tutorial for a simple example to verify your setup.

### <a id="uploading_data_files_from_localhost"></a>Uploading Data Files from Localhost (Experimental)

With GreenplumPython, you can upload data files of any format from your local machine to the server and parse them using a UDF.

This feature requires all the dependencies listed in the [Requirements](#topic_requirements) section for creating UDFs.

For more usage instructions, see the documentation for **`DataFrame.from_files()`**.


### <a id="installing_python_packages"></a>Installing Python Packages (Experimental)

With GreenplumPython, you can upload Python packages from your local machine and install them directly on the server.

This is especially useful when the server cannot access the PyPI service directly.

Because the installation is performed via a UDF on the server, this feature requires all dependencies listed in the [Requirements](#topic_requirements) section.

For detailed instructions, see the documentation for **`Database.install_packages()`**.


## <a id="module_ref"></a>Module References

The greenplumpython library contains the following modules:

### <a id="db"></a>Database

```
Database
********

Manage connection to Greenplum/PostgreSQL database.

class db.Database

   Bases: "object"

   Representation of a database in which data is located and
   computation is performed.

   Each "Database" object is tied to a connection to the remote
   database system.

   close()

      Close the database connection.

      Return type:
         None

   create_dataframe(table_name=None, schema=None, rows=None, columns=None, column_names=None, files=None, parser=None)

      Create a "DataFrame" from a database table, or a set of data.

      Parameters:
         * **table_name** (*str** | **None*) -- str: name of table in
           Database

         * **schema** (*str** | **None*) -- str: name of schema in
           Database

         * **rows** (*List**[**Tuple**[**Any**, **...**] **|
           **Dict**[**str**, **Any**]**] **| **None*) --
           List[Union[Tuple[Any, ...], Dict[str, Any]]]: a List of
           rows

         * **columns** (*Dict**[**str**, **Iterable**[**Any**]**] **|
           **None*) -- Dict[str, List[Any]]: a dict of columns

         * **column_names** (*Iterable**[**str**] **| **None*) --
           Iterable[str]: List of given column names

         * **files** (*List**[**str**] **| **None*)

         * **parser** (*NormalFunction** | **None*)

      -[ Example ]-

      To create "DataFrame" from a database table:

         >>> cursor.execute("DROP TABLE IF EXISTS one_column_table")
         >>> cursor.execute(
         ...     "CREATE TABLE one_column_table AS SELECT 42 as id;")
         >>> df_from_table = db.create_dataframe(table_name="one_column_table")
         >>> df_from_table
         ----
          id
         ----
          42
         ----
         (1 row)

      To create "DataFrame" from a predefined set of data:

         >>> rows = [(1,), (2,), (3,)]
         >>> df_from_rows = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df_from_rows
         ----
          id
         ----
           1
           2
           3
         ----
         (3 rows)
         >>> columns = {"a": [1, 2, 3], "b": [1, 2, 3]}
         >>> t_from_columns = db.create_dataframe(columns=columns)
         >>> t_from_columns
         -------
          a | b
         ---+---
          1 | 1
          2 | 2
          3 | 3
         -------
         (3 rows)

   apply(func, expand=False, column_name=None)

      Apply a function in database without depending on a "DataFrame".

      This is primarily for applying functions on adaptable Python
      objects as constants in database.

      The arguments and return type is similar to "apply()" except
      that parameter "func" takes no argument.

      -[ Example ]-

         >>> @gp.create_function
         ... def add(a: int, b: int) -> int:
         ...     return a + b
         >>> db.apply(lambda: add(1, 2), column_name="sum")
         -----
          sum
         -----
            3
         -----
         (1 row)

      Parameters:
         * **func** (*Callable**[**[**]**, **FunctionExpr**]*)

         * **expand** (*bool*)

         * **column_name** (*str** | **None*)

      Return type:
         DataFrame

   assign(**new_columns)

      Assign new columns by calling functions in database.

      Parameters:
         **new_columns** (*Callable**[**[**]**, **Any**]*) -- a "dict"
         whose keys are column names and values are "Callable"
         returning column data when applied to constant value in
         database.

      Returns:
         GreenplumPython DataFrame resulted with assigned columns

      Return type:
         DataFrame

      -[ Example ]-

         >>> abs = gp.function("abs")
         >>> db.assign(abs=lambda: abs(-42))
         -----
          abs
         -----
           42
         -----
         (1 row)

   install_packages(requirements)

      Install the required Python packages on the server host.

      The packages will be installed to the currently activated Python
      environment.

      Parameters:
         **requirements** (*str*) -- specification of what packages
         are required to be installed. The format is the same as the
         rquirements file used by "pip". It can be obtained by reading
         an existing requirements file in text mode.

      Return type:
         None

      -[ Example ]-

      See Installing Python Packages on Server without Internet
      (Experimental) for more details.

      Note:

        This function only installs packages on the server host that
        GreenplumPython directly connects to. If your database server
        spreads across multiple hosts, additional operations are
        required to make the packages available on all hosts.One
        simple way to achieve this is to setup an NFS share on all
        hosts. Refer to Installing Python Packages on Server
        without Internet (Experimental) for a simple working example.

      Warning:

        This function is currently **experimental** and the interface
        is subject to change.

db.database(uri=None, params={})

   Open a connection to database with connection URI or parameters.

   Parameters:
      * **uri** (*str** | **None*) -- connection URI to the database.
        Refer to the libpq documentation on connection URI for
        detailed usage.

      * **params** (*Dict**[**str**, **str** | **None**]*) --
        connection parameters to the database. Refer to the
        libpq documentation on parameter keywords for detailed usage.
        The parameter will be ignored and will **not** be passed to
        the remote database server if its value is "None".

   Return type:
      *Database*

```

### <a id="df"></a>DataFrame

```
DataFrame
*********

DataFrame is the core data structure in GreenplumPython.

Conceptually, a DataFrame is a two-dimensional structure containing
data.

In the data science world, a DataFrame in GreenplumPython, referred to
as "gp.DataFrame", is similar to a DataFrame in pandas, except that:

* Data in a "gp.DataFrame" is lazily evaluated rather than eagerly.
  That is, they are computed only when they are observed. This can
  improve efficiency in many cases.

* Data in a "gp.DataFrame" is located and manipulated on a remote
  database system rather than locally. As a consequence,

     * Retrieving them from the database system can be expensive.
       Therefore, once the data of a "gp.DataFrame" is fetched from
       the database system, it will be cached locally for later use.

     * They might be modified concurrently by other users of the
       database system. You might need to use "refresh()" to sync the
       updates if the data becomes stale.

In the database world, a "gp.DataFrame" is similar to a **materialized
view** in a database system in that:

* They both result from a possibly complex query.

* They both hold data, as opposed to views.

* The data can become stale due to concurrent modification. And the
  "refresh()" method is similar to the "REFRESH MATERIALIZED VIEW"
  command in PostgreSQL for syncing updates.

class dataframe.DataFrame

   Bases: "object"

   Representation of GreenplumPython DataFrame object.

   property is_saved: bool

      Check whether the current dataframe is saved in database.

   __getitem__(_) -> DataFrame
   __getitem__(column_names: List[str]) -> DataFrame
   __getitem__(predicate: Callable[[DataFrame], Expr]) -> DataFrame
   __getitem__(column_name: str) -> Expr
   __getitem__(rows: slice) -> DataFrame

      Select parts of the "DataFrame".

      Returns: "Column" or "DataFrame"

         * Returns: a "Column" of the current "DataFrame"

           When want to use "Column" for computation rather for
           observing data:

           Args: key: "string"

            id_col = dataframe["id"]

         * Returns: a new "DataFrame" from the current "DataFrame" per
           the type of key:

              * When want to retrieve some columns of "DataFrame":

                Args: key: "list" of columns

                Returns: "DataFrame" with the subset of columns,
                a.k.a. targets

                 id_dataframe = dataframe[["id"]]

              * When want to filter "DataFrame" on "Column" with
                conditions:

                Args: key: "Expr"

                Returns: "DataFrame" with subset of rows per the value
                of the Expr

                 id_cond_dataframe = dataframe[lambda t: t["id"] == 0]

              * When want to retrieve a portion of "DataFrame":

                Args: key: "slice"

                Returns: "DataFrame" with the portion of consecutive
                rows

                 slice_dataframe = tab[2:5]

   where(predicate)

      Filter the "DataFrame" by applying the predicate.

      Return the "DataFrame" filtered by "Expr".

      Parameters:
         **predicate** (*Callable**[**[**DataFrame**]**, **Expr**]*)
         -- "Expr" : where condition statement.

      Returns:
         "DataFrame" filtered according to "Expr" that is passed in
         argument.

      Return type:
         DataFrame

      -[ Example ]-

         >>> rows = [(i,) for i in range(-10, 10)]
         >>> series = db.create_dataframe(rows=rows, column_names=["id"])
         >>> series.where(lambda df: df["id"] > 0)
         ----
          id
         ----
           1
           2
           3
           4
           5
           6
           7
           8
           9
         ----
         (9 rows)

   apply(func, expand=False, column_name=None)

      Apply a dataframe function to the self "DataFrame".

      Parameters:
         * **func** (*Callable**[**[**DataFrame**]**,
           **FunctionExpr**]*) --

           A Python function that

           * takes the self "DataFrame" as the only parameter, and

           * returns the result of a dataframe function, which can be
             a                    "NormalFunction", a
             "AggregateFunction" or a
             "ColumnFunction"

         * **expand** (*bool*) -- whether to expand the multi-valued
           result into columns of the resulting "DataFrame".

         * **column_name** (*str** | **None*) -- name of the column of
           the return value in the resulting "DataFrame".

      Returns:
         A "DataFrame" of returned values of the function.

      Return type:
         DataFrame

      -[ Example ]-

      To compute the absolute value of a serie of numbers:

         >>> rows = [(i,) for i in range(-10, 0)]
         >>> series = db.create_dataframe(rows=rows, column_names=["id"])
         >>> abs = gp.function("abs")
         >>> result = series.apply(lambda df: abs(df["id"]))
         >>> result
         -----
          abs
         -----
           10
           9
           8
           7
           6
           5
           4
           3
           2
           1
         -----
         (10 rows)

      To transform colums into other types, see the following example.
      Suppose *label* function takes a *str* and a *int*, it joins
      them into a string and returns:

         >>> rows = [(i,) for i in range(10)]
         >>> series = db.create_dataframe(rows=rows, column_names=["id"])
         >>> @gp.create_function
         ... def label(prefix: str, id: int) -> str:
         ...     prefix = "id"
         ...     return f"{prefix}_{id}"

         >>> result = series.apply(lambda t: label("label", t["id"]),
         ...                       column_name = "label")
         >>> result
         -------
          label
         -------
          id_0
          id_1
          id_2
          id_3
          id_4
          id_5
          id_6
          id_7
          id_8
          id_9
         -------
         (10 rows)

   assign(**new_columns)

      Add new columns to the current "DataFrame". Existing columns
      cannot be reassigned.

      Parameters:
         **new_columns** (*Callable**[**[**DataFrame**]**, **Any**]*)
         -- a *dict* whose keys are column names and values are
         "Callable" which returns column data when is applied to the
         current "DataFrame".

      Returns:
         a new "DataFrame" including the new assigned columns.

      Return type:
         DataFrame

      -[ Example ]-

         >>> rows = [(i,) for i in range(-10, 0)]
         >>> series = db.create_dataframe(rows=rows, column_names=["id"])
         >>> abs = gp.function("abs")
         >>> results = series.assign(abs=lambda nums: abs(nums["id"]))
         >>> results
         -----------
          id  | abs
         -----+-----
          -10 |  10
          -9  |   9
          -8  |   8
          -7  |   7
          -6  |   6
          -5  |   5
          -4  |   4
          -3  |   3
          -2  |   2
          -1  |   1
         -----------
         (10 rows)

   order_by(column_name, ascending=None, nulls_first=None, operator=None)

      Sort "DataFrame" based on the configuration.

      Parameters:
         * **column_name** (*str*) -- name of column to order the
           dataframe by.

         * **ascending** (*bool** | **None*) -- Define ascending of
           order, True = ASC / False = DESC.

         * **nulls_first** (*bool** | **None*) -- Define if nulls will
           be ordered first or last, True = First / False = Last.

         * **operator** (*str** | **None*) -- Define order by using
           operator. **Can't combine with ascending.**

      Returns:
         Specification on ordering of the current "DataFrame".

      Return type:
         "DataFrameOrdering"

      -[ Example ]-

         >>> columns = {"id": [3, 1, 2], "b": [1, 2, 3]}
         >>> t = gp.DataFrame.from_columns(columns, db=db)
         >>> result = t.order_by("id")[:]
         >>> result
         --------
          id | b
         ----+---
           1 | 2
           2 | 3
           3 | 1
         --------
         (3 rows)

   join(other, how='', cond=None, on=None, self_columns={'*'}, other_columns={'*'})

      Join the current "DataFrame" with another using the given
      arguments.

      Parameters:
         * **other** (*DataFrame*) -- "DataFrame" to join with

         * **how** (*Literal**[**''**, **'left'**, **'right'**,
           **'outer'**, **'inner'**, **'cross'**]*) --

           How the two "DataFrame" are joined. The value can be one
           of:

           * *"INNER"*: inner join,

           * *"LEFT"*: left outer join,

           * *"RIGHT"*: right outer join,

           * *"FULL"*: full outer join, or

           * *"CROSS"*: cross join, i.e. the Cartesian product

           The default value *""* is equivalent to "INNER".

         * **cond** (*Callable**[**[**DataFrame**, **DataFrame**]**,
           **Expr**] **| **None*) -- "Callable" lambda function as the
           join condition

         * **on** (*str** | **Iterable**[**str**] **| **None*) -- a
           list of column names that exists in both *DataFrames* to
           join on. "cond" and "on" cannot be used together.

         * **self_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*) -- A "dict" whose keys are the column
           names of the current dataframe to be included in the
           resulting dataframe. The value, if not *None*, is used for
           renaming the corresponding key to avoid name conflicts.
           Asterisk ""*"" can be used as a key to indicate all
           columns.

         * **other_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*) -- Same as *self_columns*, but for the
           **other** "DataFrame".

      Return type:
         *DataFrame*

      Note:

        When using ""*"" as key in *self_columns* or *other_columns*,
        ensure that there will not be more than one column with
        the same name by applying proper renaming. Otherwise, there
        will be an error.

      -[ Example ]-

         >>> age_rows = [("alice", 18), ("bob", 19), ("carol", 19)]
         >>> student = gp.DataFrame.from_rows(
         ...     age_rows, column_names=["name", "age"], db=db)
         >>> result = student.join(
         ...     student,
         ...     on="age",
         ...     self_columns={"*"},
         ...     other_columns={"name": "name_2"})
         >>> result
         ----------------------
          name  | age | name_2
         -------+-----+--------
          alice |  18 | alice
          bob   |  19 | carol
          bob   |  19 | bob
          carol |  19 | carol
          carol |  19 | bob
         ----------------------
         (5 rows)

   inner_join(other, *, how='INNER', cond=None, on=None, self_columns={'*'}, other_columns={'*'})

      Inner joins the current "DataFrame" with another "DataFrame".

      Equivalent to calling "join()" with *how="INNER"*.

      Parameters:
         * **other** (*DataFrame*)

         * **how** (*Literal**[**''**, **'left'**, **'right'**,
           **'outer'**, **'inner'**, **'cross'**]*)

         * **cond** (*Callable**[**[**DataFrame**, **DataFrame**]**,
           **Expr**] **| **None*)

         * **on** (*str** | **Iterable**[**str**] **| **None*)

         * **self_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

         * **other_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

      Return type:
         DataFrame

   left_join(other, *, how='LEFT', cond=None, on=None, self_columns={'*'}, other_columns={'*'})

      Left-outer joins the current "DataFrame" with another
      "DataFrame".

      Equivalent to calling "join()" with *how="LEFT"*.

      Parameters:
         * **other** (*DataFrame*)

         * **how** (*Literal**[**''**, **'left'**, **'right'**,
           **'outer'**, **'inner'**, **'cross'**]*)

         * **cond** (*Callable**[**[**DataFrame**, **DataFrame**]**,
           **Expr**] **| **None*)

         * **on** (*str** | **Iterable**[**str**] **| **None*)

         * **self_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

         * **other_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

      Return type:
         DataFrame

   right_join(other, *, how='RIGHT', cond=None, on=None, self_columns={'*'}, other_columns={'*'})

      Right-outer joins the current "DataFrame" with another
      "DataFrame".

      Equivalent to calling "join()" with *how="RIGHT"*.

      Parameters:
         * **other** (*DataFrame*)

         * **how** (*Literal**[**''**, **'left'**, **'right'**,
           **'outer'**, **'inner'**, **'cross'**]*)

         * **cond** (*Callable**[**[**DataFrame**, **DataFrame**]**,
           **Expr**] **| **None*)

         * **on** (*str** | **Iterable**[**str**] **| **None*)

         * **self_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

         * **other_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

      Return type:
         DataFrame

   full_join(other, *, how='FULL', cond=None, on=None, self_columns={'*'}, other_columns={'*'})

      Full-outer joins the current "DataFrame" with another
      "DataFrame".

      Equivalent to calling "join()" with argutment *how="FULL"*.

      Parameters:
         * **other** (*DataFrame*)

         * **how** (*Literal**[**''**, **'left'**, **'right'**,
           **'outer'**, **'inner'**, **'cross'**]*)

         * **cond** (*Callable**[**[**DataFrame**, **DataFrame**]**,
           **Expr**] **| **None*)

         * **on** (*str** | **Iterable**[**str**] **| **None*)

         * **self_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

         * **other_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

      Return type:
         DataFrame

   cross_join(other, *, how='CROSS', cond=None, on=None, self_columns={'*'}, other_columns={'*'})

      Cross joins the current "DataFrame" with another "DataFrame",
      i.e. the Cartesian product.

      Equivalent to calling "join()" with *how="CROSS"*.

      Parameters:
         * **other** (*DataFrame*)

         * **how** (*Literal**[**''**, **'left'**, **'right'**,
           **'outer'**, **'inner'**, **'cross'**]*)

         * **cond** (*Callable**[**[**DataFrame**, **DataFrame**]**,
           **Expr**] **| **None*)

         * **on** (*str** | **Iterable**[**str**] **| **None*)

         * **self_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

         * **other_columns** (*Dict**[**str**, **str** | **None**] **|
           **Set**[**str**]*)

      Return type:
         DataFrame

   refresh()

      Refresh the local cache of "DataFrame".

      After displayed dataframe, its content has been cached in local.
      All modifications made between last cache and this refresh are
      not updated in local.

      The local cache if used to iterate the "DataFrame" instance
      locally.

      Returns:
         self

      Return type:
         *DataFrame*

      -[ Example ]-

         >>> cursor.execute("DROP TABLE IF EXISTS t_refresh;")
         >>> nums = db.create_dataframe(rows=[(i,) for i in range(5)], column_names=["num"])
         >>> df = nums.save_as("t_refresh", column_names=["num"], temp=False).order_by("num")[:]
         >>> df
         -----
          num
         -----
            0
            1
            2
            3
            4
         -----
         (5 rows)
         >>> cursor.execute("INSERT INTO t_refresh(num) VALUES (5);")
         >>> df
         -----
          num
         -----
            0
            1
            2
            3
            4
         -----
         (5 rows)
         >>> df.refresh()
         -----
          num
         -----
            0
            1
            2
            3
            4
            5
         -----
         (6 rows)
         >>> cursor.execute("DROP TABLE t_refresh;")

      Note:

        *cursor* is a predefined Psycopg Cursor which connects to the
        same database in another session with auto-commit enabled.

   save_as(table_name=None, column_names=[], temp=False, storage_params={}, drop_if_exists=False, drop_cascade=False, schema=None, distribution_type=None, distribution_key=None)

      Save the GreenplumPython "Dataframe" as a *table* into the
      database.

      And return a new instance of "DataFrame" that represents the
      newly saved *table*.

      After running this function, if *temp is False*, you can also
      use "create_dataframe(table_name)()" to create a new "Dataframe"
      next time.

      Parameters:
         * **table_name** (*str** | **None*) -- name of table in
           database, required to be unique in the schema.

         * **temp** (*bool*) -- whether table is temporary. Temp
           tables will be dropped after the database connection is
           closed.

         * **column_names** (*List**[**str**]*) -- list of column
           names

         * **storage_params** (*dict**[**str**, **Any**]*) --
           storage_parameter of gpdb, reference
           https://docs.vmware.com/en/VMware-Tanzu-Greenplum/7
           /greenplum-database/GUID-ref_guide-sql_commands-
           CREATE_TABLE_AS.html

         * **schema** (*str** | **None*) -- schema of the table for
           avoiding name conflicts.

         * **distribution_type** (*Literal**[**None**, **'randomly'**,
           **'replicated'**, **'hash'**]*) -- type of distribution by.

         * **distribution_key** (*Set**[**str**] **| **None*) --
           distribution key.

         * **drop_if_exists** (*bool*) -- bool to indicate if drop
           table if exists.

         * **drop_cascade** (*bool*) -- bool to indicate if drop
           cascade table.

      Returns:
         "DataFrame" represents the newly saved table

      Return type:
         DataFrame

      -[ Example ]-

         >>> nums = db.create_dataframe(rows=[(i,) for i in range(5)], column_names=["num"])
         >>> df = nums.save_as("t_saved", column_names=["num"], temp=True)
         >>> df.order_by("num")[:]
         -----
          num
         -----
            0
            1
            2
            3
            4
         -----
         (5 rows)
         >>> t_saved = db.create_dataframe(table_name="t_saved")
         >>> t_saved.order_by("num")[:]
         -----
          num
         -----
            0
            1
            2
            3
            4
         -----
         (5 rows)

   create_index(columns, method='btree', name=None)

      Create an index for the current dataframe for fast searching.

      The current dataframe is required to be saved before creating
      index.

      Parameters:
         * **columns** (*Set**[**str**] **| **Dict**[**str**,
           **str**]*) -- "Set" of columns of the current dataframe to
           create index on. Optionally, an operator class can be
           specified for each column by passing a "Dict" with column
           names as keys and their operator class names as values.

         * **method** (*str*) -- name of the index access method.

         * **name** (*str** | **None*) -- name of the index.

      Returns:
         Dataframe with key columns indexed.

      Return type:
         *DataFrame*

   group_by(*column_names)

      Group the current GreenplumPython "DataFrame" by *column_names*.

      Parameters:
         **column_names** (*str*) -- one or more column names of the
         "DataFrame".

      Returns:
         a set of groups of the current "DataFrame". Each group is
         identified by a different set of values of the columns in the
         arguments.

      Return type:
         "DataFrameGroupingSet"

   distinct_on(*column_names)

      Deduplicate the current "DataFrame" with respect to the given
      columns.

      This function follows the *DISTINCT ON* syntax in PostgreSQL.

      Parameters:
         **column_names** (*str*) -- names of the current
         "DataFrame"'s columns.

      Returns:
         the "DataFrame" containing only the distinct values of the
         given columns.

      Return type:
         "DataFrame"

      -[ Example ]-

         >>> students = [("alice", 18), ("bob", 19), ("carol", 19)]
         >>> student = gp.DataFrame.from_rows(students, column_names=["name", "age"], db=db)
         >>> student.distinct_on("age")[['age']]
         -----
          age
         -----
           18
           19
         -----
         (2 rows)

      Note:

        Since both "bob" and "carol" have the same age 19,
        student.distinct_on("age") will randomly pick one of them for
        the name column. Use "[['age']]" to make sure the result is
        stable.

   property unique_key: List[str]

      Return unique key.

   check_unique(columns)

      Check whether a given set of columns, i.e. key, is unique.

      Parameters:
         **columns** (*set**[**str**]*) -- set of columns name to be
         checked

      Returns:
         self checked

      Return type:
         "DataFrame"

   classmethod from_table(table_name, db, schema=None)

      Return a "DataFrame" which represents the given table in the
      "Database".

      Parameters:
         * **table_name** (*str*) -- table name

         * **db** (*Database*) -- database of the table

         * **schema** (*str** | **None*) -- schema of table in
           database

      Return type:
         *DataFrame*

         df = gp.DataFrame.from_table("pg_class", db=db)

   classmethod from_rows(rows, db, column_names=None)

      Return a "DataFrame" using a given list of values.

      Parameters:
         * **rows** (*Iterable**[**Tuple**[**Any**] **|
           **Dict**[**str**, **Any**]**]*) --

           * Iterable[Tuple[Any]]: a list of row values.

           * Iterable[Dict[str, Any]]: a list of key value pairs to
             determine the columns and rows. The column names are
             decided by the keys of the first dictionary element if
             the *column_names* is not specified.

         * **db** (*Database*) -- "Database": database which will be
           associated with the "DataFrame".

         * **column_names** (*List**[**str**] **| **None*) --
           Iterable[str]: list of given column names.

      Returns:
         "DataFrame" generated with given values.

      Return type:
         "DataFrame"

         >>> rows = [(1,), (2,), (3,)]
         >>> df = gp.DataFrame.from_rows(rows, db=db, column_names=["id"])
         >>> df
          ----
           id
          ----
           1
           2
           3
          ----
          (3 rows)

         >>> dict_list = [{"id": 1, "val": "11"}, {"id": 2, "val": "22"}]
         >>> df = gp.DataFrame.from_rows(dict_list, db=db)
         >>> df
          ----------
           id | val
          ----+-----
            1 | 11
            2 | 22
          ----------
          (2 rows)

   classmethod from_columns(columns, db)

      Return a "DataFrame" using list of columns values given.

      Parameters:
         * **columns** (*Dict**[**str**, **Iterable**[**Any**]**]*) --
           Dict[str, List[Any]]: List of column values.

         * **db** (*Database*) -- "Database": database which will be
           associated with the "DataFrame".

      Returns:
         the "DataFrame" generated with given values.

      Return type:
         "DataFrame"

      -[ Example ]-

         >>> columns = {"a": [1, 2, 3], "b": [1, 2, 3]}
         >>> t = gp.DataFrame.from_columns(columns, db=db)
         >>> t
         -------
          a | b
         ---+---
          1 | 1
          2 | 2
          3 | 3
         -------
         (3 rows)

   embedding()

      Enable embedding-based similarity search on columns of the
      current "DataFrame".

      -[ Example ]-

      See Generating, Indexing and Searching Embeddings (Experimental)
      for more details.

      Warning:

        This function is currently **experimental** and the interface
        is subject to change.

      Return type:
         Embedding

   classmethod from_files(files, parser, db)

      Create a DataFrame with data read from files.

      Parameters:
         * **files** (*list**[**str**]*) -- list of file paths. Each
           path ends with the path of the same file on client, without
           links resolved.

         * **parser** (*NormalFunction*) -- a UDF that parses the
           given files on server. The UDF is required to - take the
           file path as its only argument and - returns a set of
           parsed records in the returning DataFrame.

         * **db** (*Database*) -- Database that the DataFrame to be
           created in.

      Returns:
         DataFrame containing the parsed data from the given files.

      Return type:
         DataFrame

      Warning:

        This function is currently **experimental** and the interface
        is subject to change.

   describe()

      Return a dictionary summarizing the column information of the
      dataframe, conditional on the table existing in the database.

      Returns:
         Dictionary containing the column names and types.

      Return type:
         dict[str, str]
```

### <a id="expr"></a>Expression

```
Expression
**********

This module contains classes for representing expressions.

class expr.Expr

   Bases: "object"

   Representation of an expression for "Column" transformation.

   __and__(other)

      Operator "&" for logical "AND".

      Returns a Binary Expression AND between self and another "Expr"
      or constant

      -[ Example ]-

         >>> import greenplumpython.builtins.functions as F
         >>> df = db.assign(id=lambda: F.generate_series(0, 9))
         >>> df[lambda t: (t["id"] >= 3) & (t["id"] < 8)].order_by("id")[:]
         ----
          id
         ----
           3
           4
           5
           6
           7
         ----
         (5 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __or__(other)

      Operator "|" for logical "OR".

      Returns a Binary Expression OR between self and another "Expr"
      or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (-2,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df[lambda t: (t["id"] >= 3) | (t["id"] < 0)].order_by("id")[:]
         ----
          id
         ----
          -2
           3
         ----
         (2 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __eq__(other)

      Operator "==".

      Returns a Binary Expression EQUAL between self and another
      "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (2,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df[lambda t: t["id"] == 2].order_by("id")[:]
         ----
          id
         ----
           2
           2
         ----
         (2 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __lt__(other)

      Operator "<".

      Returns a Binary Expression LESS THAN between self and another
      "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df[lambda t: t["id"] < 3].order_by("id")[:]
         ----
          id
         ----
           1
           2
         ----
         (2 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __le__(other)

      Operator "<=".

      Returns a Binary Expression LESS EQUAL between self and another
      "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df[lambda t: t["id"] <= 3].order_by("id")[:]
         ----
          id
         ----
           1
           2
           3
         ----
         (3 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __gt__(other)

      Operator ">".

      Returns a Binary Expression GREATER THAN between self and
      another "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df[lambda t: t["id"] > 3].order_by("id")[:]
         ----
          id
         ----
           4
         ----
         (1 row)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __ge__(other)

      Operator ">=".

      Returns a Binary Expression GREATER EQUAL between self and
      another "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df[lambda t: t["id"] >= 3].order_by("id")[:]
         ----
          id
         ----
           3
           4
         ----
         (2 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __ne__(other)

      Operator "!=".

      Returns a Binary Expression NOT EQUAL between self and another
      "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (2,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df[lambda t: t["id"] != 2].order_by("id")[:]
         ----
          id
         ----
           1
           3
         ----
         (2 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __mod__(other)

      Operator "%".

      Returns a Binary Expression Modulo between an "Expr" and another
      "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(mod2=lambda t: t["id"] % 2).order_by("id")[:]
         -----------
          id | mod2
         ----+------
           1 |    1
           2 |    0
           3 |    1
           4 |    0
         -----------
         (4 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __add__(other)

      Operator "+".

      Returns a Binary Expression Addition between an "Expr" and
      another "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(next=lambda t: t["id"] + 1).order_by("id")[:]
         -----------
          id | next
         ----+------
           1 |    2
           2 |    3
           3 |    4
           4 |    5
         -----------
         (4 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __sub__(other)

      Operator "-".

      Returns a Binary Expression Subtraction between an "Expr" and
      another "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(prev=lambda t: t["id"] - 1).order_by("id")[:]
         -----------
          id | prev
         ----+------
           1 |    0
           2 |    1
           3 |    2
           4 |    3
         -----------
         (4 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __mul__(other)

      Operator "*".

      Returns a Binary Expression Multiplication between an "Expr" and
      another "Expr" or constant

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(double=lambda t: t["id"] * 2).order_by("id")[:]
         -------------
          id | double
         ----+--------
           1 |      2
           2 |      4
           3 |      6
           4 |      8
         -------------
         (4 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __truediv__(other)

      Operator "/".

      Returns a Binary Expression Division between an "Expr" and
      another "Expr" or constant. It results integer division between
      two integers, and true division if one of the arguments is a
      float.

      -[ Example ]-

         >>> rows = [(1,), (2,), (3,), (4,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(true_div=lambda t: t["id"] / 2).order_by("id")[:]
         ---------------
          id | true_div
         ----+----------
           1 |        0
           2 |        1
           3 |        1
           4 |        2
         ---------------
         (4 rows)

      Parameters:
         **other** (*Any*)

      Return type:
         *BinaryExpr*

   __pos__()

      Operator "+".

      Returns a Unary Expression POSITIVE of self

      -[ Example ]-

         >>> rows = [(1,), (2,), (-3,), (-2,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(pos=lambda t: +t["id"]).order_by("id")[:]
         ----------
          id | pos
         ----+-----
          -3 |  -3
          -2 |  -2
           1 |   1
           2 |   2
         ----------
         (4 rows)

      Return type:
         *UnaryExpr*

   __neg__()

      Operator "-".

      Returns a Unary Expression NEGATIVE of self

      -[ Example ]-

         >>> rows = [(1,), (2,), (-3,), (-2,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(neg=lambda t: -t["id"]).order_by("id")[:]
         ----------
          id | neg
         ----+-----
          -3 |   3
          -2 |   2
           1 |  -1
           2 |  -2
         ----------
         (4 rows)

      Return type:
         *UnaryExpr*

   __abs__()

      Operator "abs()".

      Returns a Unary Expression ABSOLUTE of self

      -[ Example ]-

         >>> rows = [(1,), (2,), (-3,), (-2,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(abs=lambda t: abs(t["id"])).order_by("id")[:]
         ----------
          id | abs
         ----+-----
          -3 |   3
          -2 |   2
           1 |   1
           2 |   2
         ----------
         (4 rows)

      Return type:
         *UnaryExpr*

   __invert__()

      Operator "~" for logical "NOT".

      Returns a Unary Expression NOT of self

      -[ Example ]-

         >>> rows = [(1, True,), (2, False,), (3, False,), (4, True,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id", "is"])
         >>> df.assign(inv=lambda t: ~t["is"]).order_by("id")[:]
         --------------------
          id | is    | inv
         ----+-------+-------
           1 |     1 |     0
           2 |     0 |     1
           3 |     0 |     1
           4 |     1 |     0
         --------------------
         (4 rows)

      Return type:
         *UnaryExpr*

   like(pattern)

      Return BinaryExpr for pattern matching with the *LIKE* clause in
      SQL.

      Parameters:
         **pattern** (*str*) -- str: regex pattern

      Returns:
         Expr

      Return type:
         *BinaryExpr*

      -[ Example ]-

         >>> rows = [("aaa",), ("bba",), ("acac",)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(
         ...     a_start=lambda t: t["id"].like(r"a%"),
         ...     a_end=lambda t: t["id"].like(r"%a"),
         ...     a_middle=lambda t: t["id"].like(r"%a%"),
         ...     a_sec_posi=lambda t: t["id"].like(r"_a%")
         ... ).order_by("id")[:]
         ------------------------------------------------
          id   | a_start | a_end | a_middle | a_sec_posi
         ------+---------+-------+----------+------------
          aaa  |       1 |     1 |        1 |          1
          acac |       1 |     0 |        1 |          0
          bba  |       0 |     1 |        1 |          0
         ------------------------------------------------
         (3 rows)

   in_(container)

      Test whether each value of current "Expr" is in the container.

      It is analogous to the built-in *in* operator of Python and SQL.

      Parameters:
         **container** (*Expr** | **List**[**Any**]*) -- A collection
         of values. It can either be another "Expr" representing a
         transformed column of GreenplumPython "DataFrame", or a
         *list* of values of the same type as the current "Expr".

      Returns:
         A boolean "Expr" whose values are of the                same
         length as the current "Expr".

      Return type:
         "InExpr"

      -[ Example ]-

         >>> rows = [(i,) for i in range(5)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.assign(in_list=lambda t: t["id"].in_([1, 2, 3])).order_by("id")[:]
         --------------
          id | in_list
         ----+---------
           0 |       0
           1 |       1
           2 |       1
           3 |       1
           4 |       0
         --------------
         (5 rows)

class expr.BinaryExpr

   Bases: "Expr"

   Representation of a Binary Expression.

class expr.UnaryExpr

   Bases: "Expr"

   Representation of a Unary Expression.

class expr.InExpr

   Bases: "Expr"
```

### <a id="col"></a>Column

```
Column
******

Utilties to access a column and one field of a column if the column is
composite.

class col.ColumnField

   Bases: "Expr"

   Inherited from "Expr".

   Representation of a field of a "Column" of composite type. This
   type allows to access to the fields in a dict-like manner.

class col.Column

   Bases: "Expr"

   Inherited from "Expr".

   Representation of a Python object "Column".

   __getitem__(field_name)

      Get access to a field of the current column.

      Parameters:
         **field_name** (*str*) -- str

      Returns:
         Field of the column with the specified name.

      Return type:
         *ColumnField*
```

### <a id="row"></a>Row

```
Row
***

This module creates a Python object "Row" for GreenplumPython
DataFrame iteration.

class row.Row

   Bases: "Mapping"["str", "Any" | "List"["Any"]]

   Represents a row of "DataFrame".

   A "Row" is conceptually an immutable "dict".

   Row is a subclass of "abc.Mapping" and it must implement all the
   methods in the latter class, as specified in the document of the
   built-in Abstract Base Class (ABC) module.

   __getitem__(column_name)

      Get the value of the column by the specified name.

      Parameters:
         **column_name** (*str*)

      Return type:
         *Any*

   keys()

      Return Iterable of column names of row.

      Returns:
         Iterable of column names

      Return type:
         Iterable[str]

   values()

      Return Iterable of values of row.

      Returns:
         Iterable[Any]

      Return type:
         *Iterable*[*Any*]

   items() -> a set-like object providing a view on D's items

      Return type:
         *Iterable*[*Tuple*[str, *Any*]]
```

### <a id="func"></a>Function

```
Function
********

To create and call Greenplum/PostgreSQL UDFs or UDAs.

class func.AggregateFunction

   Represent an aggregate function.

   The function can be applied to:

   * a "DataFrame" with "apply()", where the function        will
     aggregate data in the entire dataframe;

   * a "DataFrameGroupingSet" with "assign()"        or "apply()",
     where the function will        aggregate each group of data.

   An "AggregateFunction" is mapped to a User-Defined Aggregate (UDA)
   function in database.

   When called, the arguments of an "AggregateFunction" can be

   * "Column" of a "DataFrame"; or

   * constant values represented as Python objects.

   And the "AggregateFunction" returns one value aggregating data in
   all rows of the "DataFrame" or a group in the
   "DataFrameGroupingSet".

   __call__(*args)

      Call the dataframe function with the given arguments.

      Parameters:
         **args** (*Any*)

      Return type:
         *FunctionExpr*

   distinct(*args)

      Apply the current aggregate function to each distinct set of the
      arguments.

      Parameters:
         **args** (*Any*) -- Argument of the aggregate function.

      Returns:
         An expression represents the function call.

      Return type:
         FunctionExpr

      -[ Example ]-

         >>> rows = [(1,), (2,), (2,), (3,), (3,), (4,)]
         >>> numbers = db.create_dataframe(rows=rows, column_names=["val"])
         >>> count = gp.aggregate_function("count")
         >>> results = numbers.group_by().assign(
         ...     unique_numbers_count=lambda t: count.distinct(t["val"]))
         >>> results
         ----------------------
          unique_numbers_count
         ----------------------
                             4
         ----------------------
         (1 row)

   property transition_function: NormalFunction

      Return the transition function of the aggregate function.

class func.ArrayFunctionExpr

   Inherited from "FunctionExpr".

   Specialized for an Array Function. It will array aggregate all the
   columns given by the user.

class func.ColumnFunction

   Represent a dataframe column function.

   * a "DataFrame" with "apply()", where the function        will
     operate on columns in the entire dataframe;

   * a "DataFrameGroupingSet" with "assign()"        or "apply()",
     where the function will operate        on columns of each group
     of data.

   As "NormalFunction", a "ColumnFunction" is mapped to a UDF in
   database.

   The calling convention of a "ColumnFunction" is the same as a
   "AggregateFunction". However, rather than operating on one row at a
   time, all rows of the entire column are aggregated into a "list"
   before passing to "ColumnFunction" as argument, except when the
   column is used as the grouping attribute in "group_by()".

   A "ColumnFunction" returns

   * One value of the return type when applied to a "DataFrame"; or

   * One value for each group when applied to a
     "DataFrameGroupingSet".

   Note:

     The primary use case for column function is to implement complex
     analytics such as machine learning using your favorite Python
     packages.Inside a column function, the user can operate on all
     the data, rather than only part of it. As a result, the operation
     does **not** to satisfy certain restrictions such as Additivity.
     This makes it possible to implement complex functions.

   Warning:

     However, such good usability comes at the cost of scalability.

     * Gathering data into one place makes it hard to exploit inter-
       machine parallelism when backed by an MPP database
       system like Greenplum, especially when the number of
       groups is small. Fortunately, this can be alleviated
       because many Python packages are SIMD optimized.

     * When the backing database system is PostgreSQL-derived, such as
       Greenplum, the size of one value cannot be larger than 1 GB.
       This limits the size of problems column functions
       can solve. Currently, one way to mitigate this issue
       is to break a large "DataFrame" into smaller groups
       and somehow combine the results of the column
       function for all groups.

   __call__(*args)

      Call the dataframe function with the given arguments.

      Parameters:
         **args** (*Any*)

      Return type:
         *ArrayFunctionExpr*

class func.FunctionExpr

   Inherited from "Expr".

   A Function Expression object associated with a Greenplum/PostgreSQL
   function which can be called and applied to the data in the
   database.

class func.NormalFunction

   Represent a (normal) dataframe function.

   The function can be applied to:

   * a "DataFrame" with "assign()" or "apply()";

   * a "Database" when no "DataFrame" is involved with "assign()" or
     "apply()".

   A "NormalFunction" is mapped to a User-Defined Function (UDF) in
   database.

   When called, the arguments of an "AggregateFunction" can be

   * "Column" of a "DataFrame"; or

   * constant values represented as Python objects

   and the "AggregateFunction" returns one value of the return type
   for each row of values in its arguments.

   __call__(*args)

      Call the dataframe function with the given arguments.

      Parameters:
         **args** (*Any*)

      Return type:
         *FunctionExpr*

   unwrap()

      Get the wrapped Python function in the database function.

      Return type:
         *Callable*[[...], *Any*]

func.aggregate_function(name, schema=None)

   Get access to a predefined "AggregateFunction" from the database.

   Parameters:
      * **name** (*str*) -- Name of the aggregate function.

      * **schema** (*str** | **None*) -- Schema (a.k.a namespace) of
        the aggregate function in database.

   Returns:
      The "AggregateFunction" with the specified "name" and "schema".

   Return type:
      *AggregateFunction*

   -[ Example ]-

      >>> array_agg = gp.aggregate_function("array_agg")
      >>> df = db.create_dataframe(columns={"i": range(3)})
      >>> result = df.apply(lambda t: array_agg(t['i']), column_name="aggregate_result")
      >>> result
      ------------------
       aggregate_result
      ------------------
       [0, 1, 2]
      ------------------
      (1 row)

func.create_aggregate(transition_func=None, language_handler='plpython3u')

   Create an "AggregateFunction" from the given Python function.

   Parameters:
      * **transition_func** (*Callable**[**[**...**]**, **Any**] **|
        **None*) -- the wrapped Python function carrying out the state
        transition. It needs to follow the same convention as the
        "wrapped_func" parameter of "create_function()", and the notes
        on serialization also applied here.

      * **language_handler** (*Literal**[**'plpython3u'**]*) --
        language handler to run the function in database, defaults to
        plpython3u, will also support plcontainer later.

   Returns:
      The newly created "AggregateFunction".

   Return type:
      *AggregateFunction*

   -[ Example ]-

      >>> @gp.create_aggregate
      ... def my_sum(cur_sum: int, val: int) -> int:
      ...     if cur_sum is None:
      ...         return val
      ...     return cur_sum + val

      >>> rows = [(1,) for _ in range(10)]
      >>> numbers = db.create_dataframe(rows=rows, column_names=["val"])
      >>> results = numbers.group_by().assign(result=lambda t: my_sum(t["val"]))
      >>> results
      --------
       result
      --------
           10
      --------
      (1 row)

func.create_column_function(wrapped_func=None, language_handler='plpython3u')

   Create an "ColumnFunction" from the given Python function.

   Parameters:
      * **wrapped_func** (*Callable**[**[**...**]**, **Any**] **|
        **None*) -- the wrapped Python function carrying out
        computation on columns. It needs to follow the same convention
        as the "wrapped_func" parameter of "create_function()", and
        the notes on serialization also applied here.

      * **language_handler** (*Literal**[**'plpython3u'**]*) --
        language handler to run the function in database, defaults to
        plpython3u, will also support plcontainer later.

   Returns:
      The newly created "ColumnFunction".

   Return type:
      *ColumnFunction*

   -[ Example ]-

      >>> @gp.create_column_function
      ... def my_array_summary(val_list: List[int]) -> str:
      ...     return f'Length: {len(val_list)}, Sum: {sum(val_list)}'

      >>> rows = [(1,), (2,), (3,)]
      >>> numbers = db.create_dataframe(rows=rows, column_names=["val"])
      >>> results = numbers.group_by().assign(
      ...     summary=lambda t: my_array_summary(t["val"]))
      >>> results
      -------------------
       summary
      -------------------
       Length: 3, Sum: 6
      -------------------
      (1 row)

func.create_function(wrapped_func=None, language_handler='plpython3u')

   Create a "NormalFunction" from the given Python function.

   Parameters:
      * **wrapped_func** (*Callable**[**[**...**]**, **Any**] **|
        **None*) --

        the Python function carrying out the computation. Its
        definition need to follow the conventions below:

        * The function needs to be defined with the "def" keyword.
          Lambda expressions as the wrapped function are not supported
          yet.

        * Each parameter and the return value needs to be annotated
          with native Python type. The type annotations
          will be mapped to the types in database
          automatically.

        * A "NormalFunction" can return multiple values. In that
          case, the return type of the wrapped Python function needs
          to be a Python "class" with members annotated. It is
          recommended to use "dataclasses.dataclass" as return
          type.

      * **language_handler** (*Literal**[**'plpython3u'**]*) --
        language handler to run the function in database, defaults to
        plpython3u, will also support plcontainer later.

      * **schema** -- schema name

   Returns:
      The newly created "NormalFunction".

   Return type:
      *NormalFunction*

   Note:

     The created function is actually executed on the remote database
     server. To send it to the server, when creating the dataframe
     function,

     * Package dill, by the Uncertainty Quantification
       Foundation, is used to serialize the wrapped Python
       function and its dependencies when applicable.
       Therefore, it is recommended to install dill on the host of the
       backing database server.

     * If dill is not installed on the server, or the Python versions
       between client and server does not match, the source code of
       the wrapped Python function will be transmitted to the server,
       along with all the import statements for dependencies used by
       the function. In that case, the modules imported
       need to be installed on server in advance.

   -[ Example ]-

      >>> @gp.create_function
      ... def multiply(a: int, b: int) -> int:
      ...    return a * b

      >>> db.assign(result=lambda: multiply(1, 2))
      --------
       result
      --------
            2
      --------
      (1 row)

func.function(name, schema=None)

   Get access to a predefined dataframe "NormalFunction" from
   database.

   Parameters:
      * **name** (*str*) -- Name of the function.

      * **schema** (*str** | **None*) -- Schema (a.k.a namespace) of
        the function in database.

   Return type:
      *NormalFunction*

   Returns
      The "NormalFunction" with the specified "name" and "schema".

   -[ Example ]-

      >>> generate_series = gp.function("generate_series")
      >>> db.apply(lambda: generate_series(0, 2))
      -----------------
       generate_series
      -----------------
                     0
                     1
                     2
      -----------------
      (3 rows)
```

### <a id="builtin"></a>Builtin Functions

```
Builtins Functions
******************

This module contains a list of predefined dataframe functions in
database.

greenplumpython.builtins.functions.count(arg=None)

   Count the number of rows or non-NULL values against a specified
   column or an entire table.

   -[ Example ]-

      >>> import greenplumpython.builtins.functions as F
      >>> rows = [(i,) for i in range(10)]
      >>> df = db.create_dataframe(rows=rows, column_names=["a"])
      >>> df.group_by().assign(count=lambda t: F.count())
      -------
       count
      -------
          10
      -------
      (1 row)

   Parameters:
      **arg** (*Any** | **None*)

   Return type:
      *FunctionExpr*

greenplumpython.builtins.functions.min(arg)

   Return the minimum value in a set of values.

   -[ Example ]-

      >>> import greenplumpython.builtins.functions as F
      >>> rows = [(i,) for i in range(10)]
      >>> df = db.create_dataframe(rows=rows, column_names=["a"])
      >>> df.group_by().assign(min=lambda t: F.min(t["a"]))
      -----
       min
      -----
         0
      -----
      (1 row)

   Parameters:
      **arg** (*Any*)

   Return type:
      *FunctionExpr*

greenplumpython.builtins.functions.max(arg)

   Return the maximum value in a set of values.

   -[ Example ]-

      >>> import greenplumpython.builtins.functions as F
      >>> rows = [(i,) for i in range(10)]
      >>> df = db.create_dataframe(rows=rows, column_names=["a"])
      >>> df.group_by().assign(max=lambda t: F.max(t["a"]))
      -----
       max
      -----
         9
      -----
      (1 row)

   Parameters:
      **arg** (*Any*)

   Return type:
      *FunctionExpr*

greenplumpython.builtins.functions.avg(arg)

   Calculate the average value of a set.

   -[ Example ]-

      >>> import greenplumpython.builtins.functions as F
      >>> rows = [(i,) for i in range(10)]
      >>> df = db.create_dataframe(rows=rows, column_names=["a"])
      >>> df.group_by().assign(avg=lambda t: F.avg(t["a"]))
      -----
       avg
      -----
       4.5
      -----
      (1 row)

   Parameters:
      **arg** (*Any*)

   Return type:
      *FunctionExpr*

greenplumpython.builtins.functions.sum(arg)

   Calculate the sum of a set of values.

   -[ Example ]-

      >>> import greenplumpython.builtins.functions as F
      >>> rows = [(i,) for i in range(10)]
      >>> df = db.create_dataframe(rows=rows, column_names=["a"])
      >>> df.group_by().assign(sum=lambda t: F.sum(t["a"]))
      -----
       sum
      -----
        45
      -----
      (1 row)

   Parameters:
      **arg** (*Any*)

   Return type:
      *FunctionExpr*

greenplumpython.builtins.functions.generate_series(start, stop, step=None)

   Generate a series of values from "start" to "stop", with a step
   size of "step".

   "step" defaults to 1.

   -[ Example ]-

      >>> import greenplumpython.builtins.functions as F
      >>> db.assign(id=lambda: F.generate_series(0, 9))
      ----
       id
      ----
        0
        1
        2
        3
        4
        5
        6
        7
        8
        9
      ----
      (10 rows)

   Parameters:
      * **start** (*Any*)

      * **stop** (*Any*)

      * **step** (*Any** | **None*)

   Return type:
      *FunctionExpr*
```

### <a id="type"></a>Type

```
Type
****

class type.DataType

   Represents a type of values in a "DataFrame".

   It is mapped to a type in database, including

      * A predefined type, such as "integer" for "int" and
        "text" for "str" in Python. In this case, *name* is
        specified for its name in database.

      * A user-defined composite type, for Python "class". In this
        case, a type annotation object is provided such as the defined
        "class".

   A "DataType" object is callable. when called, it casts the object
   in the argument to the mapped type in database.

class type.TypeCast

   An expression of type casting.

   -[ Example ]-

      >>> rows = [("01-01-1990",), ("05-01-98",)]
      >>> df = db.create_dataframe(rows=rows, column_names=["date_str"])
      >>> date_type = gp.type_("date")
      >>> result = df.assign(date=lambda t: date_type(t["date_str"]))
      >>> result
      -------------------------
       date_str   | date
      ------------+------------
       01-01-1990 | 1990-01-01
       05-01-98   | 1998-05-01
      -------------------------
      (2 rows)

type.type_(name, schema=None, modifier=None)

   Get access to a type predefined in database.

   Parameters:
      * **name** (*str*) -- str: name of type

      * **schema** (*str** | **None*) -- Optional[str]: name of schema

      * **modifier** (*int** | **None*) -- Optional[int]: variable or
        fixed length depending on type

   Returns:
      The predefined type as a "Type" object.

   Return type:
      *DataType*
```

### <a id="grouping"></a>Grouping

```
Grouping
********

Definitions for the result of grouping "DataFrame".

class group.DataFrameGroupingSet

   Represent a set of groups of a "DataFrame".

   It can be created from:

   * "group_by()", or

   * "DataFrameGroupingSet.union()" of multiple "group_by()".

   An "AggregateFunction" can be applied to each of the groups in
   "DataFrameGroupingSet" to obtain a summary.

   apply(func, expand=False, column_name=None)

      Apply a dataframe function to each group of the "self" grouping
      set.

      The arguemnts and the return type is the same as "apply()".

      The differences between them are

      * "apply()" operates on the entire "DataFrame", while
        this method operate on only one group.

      * For "apply()", the resulting "DataFrame" will only
        contain the return value of the function, while for this
        method, the resulting "DataFrame" will contain the
        grouping attributes as columns.

      Warning:

        An exception will be raised when the data of the resulting
        "DataFrame" is observed if there is name conflict, possibly
        due to

        * The assigned column name in "column_name" or

        * The names of members in the composite type if "expend" is
          "True"

        conflict with the name of the grouping attributes.

      -[ Example ]-

         >>> rows = [(i, i % 2 == 0) for i in range(10)]
         >>> numbers = db.create_dataframe(rows=rows, column_names=["val", "is_even"])
         >>> count = gp.aggregate_function("count")
         >>> results = numbers.group_by("is_even").apply(lambda row: count(row["*"]))
         >>> results.order_by("is_even")[:]
         -----------------
          count | is_even
         -------+---------
              5 |       0
              5 |       1
         -----------------
         (2 rows)

         >>> results = numbers.group_by("is_even").apply(lambda row: count(row["*"]), column_name='cnt')
         >>> results.order_by("is_even")[:]
         ---------------
          cnt | is_even
         -----+---------
            5 |       0
            5 |       1
         ---------------
         (2 rows)

         >>> class array_sum:
         ...     sum: int
         ...     count: int
         ...
         >>> @gp.create_column_function
         ... def my_count_sum(val_list: List[int]) -> array_sum:
         ...     return {"sum": sum(val_list), "count": len(val_list)}
         ...
         >>> results = numbers.group_by("is_even").apply(lambda t: my_count_sum(t["val"]), expand=True)
         >>> results
         -----------------------
          is_even | sum | count
         ---------+-----+-------
                0 |  25 |     5
                1 |  20 |     5
         -----------------------
         (2 rows)

      Parameters:
         * **func** (*Callable**[**[**DataFrame**]**,
           **FunctionExpr**]*)

         * **expand** (*bool*)

         * **column_name** (*str** | **None*)

      Return type:
         DataFrame

   assign(**new_columns)

      Assign new columns to the current grouping set.

      **NOTE:** Existing columns cannot be reassigned.

      Parameters:
         **new_columns** (*Callable**[**[**DataFrame**]**, **Any**]*)
         -- a "dict" whose keys are column names and values are
         "Callable"'s returning column data when applied to the
         current "DataFrameGroupingSet".

      Returns:
         "DataFrame" with the new columns.

      Return type:
         DataFrame

      -[ Example ]-

         >>> rows = [(i, i % 2 == 0) for i in range(10)]
         >>> numbers = db.create_dataframe(rows=rows, column_names=["val", "is_even"])
         >>> count = gp.aggregate_function("count")
         >>> sum = gp.aggregate_function("sum")
         >>> results = numbers.group_by("is_even").assign(
         ...     count=lambda t: count(t["val"]),
         ...     sum=lambda t: sum(t["val"]))
         >>> results.order_by("is_even")[:]
         -----------------------
          is_even | count | sum
         ---------+-------+-----
                0 |     5 |  25
                1 |     5 |  20
         -----------------------
         (2 rows)

   union(other)

      Union with another "DataFrameGroupingSet".

      When applying an aggregate function to the list, the function
      will be applied to each group in the grouping set individually.

      Parameters:
         **other** (*Callable**[**[**DataFrame**]**,
         **DataFrameGroupingSet**]*) -- a "Callable" returning the
         result of "group_by()" when applied to the current
         "DataFrame".

      Returns:
         a new instance of "DataFrameGroupingSet".

      Return type:
         DataFrameGroupingSet

      -[ Example ]-

         >>> rows = [(i, i % 2 == 0, i % 3 == 0) for i in range(6)]  # 0, 1, 2, 3, 4, 5
         >>> numbers = db.create_dataframe(rows=rows, column_names=["val", "is_even", "is_multiple_of_3"])
         >>> count = gp.aggregate_function("count")
         >>> results = (
         ...     numbers.group_by("is_even")
         ...     .union(lambda t: t.group_by("is_multiple_of_3"))
         ...     .assign(count=lambda t: count(t["val"]))
         ... )
         >>> results.order_by("is_even")[:].order_by("count")[:]
         ------------------------------------
          is_even | is_multiple_of_3 | count
         ---------+------------------+-------
                  |                1 |     2
                0 |                  |     3
                1 |                  |     3
                  |                0 |     4
         ------------------------------------
         (4 rows)
```

### <a id="ordering"></a>Ordering

```
Ordering
********

class order.DataFrameOrdering

   Ordering specification of a "DataFrame".

   __getitem__(rows)

      Return a slice of "DataFrame" in the specified order.

      Parameters:
         **rows** (*slice*) -- slice: number of first rows

      Returns:
         "DataFrame" with the rows in order

      Return type:
         DataFrame

      -[ Example ]-

         >>> rows = [(4,), (3,), (2,), (1,)]
         >>> df = db.create_dataframe(rows=rows, column_names=["id"])
         >>> df.order_by("id")[:]
         ----
         id
         ----
         1
         2
         3
         4
         ----
         (4 rows)

   order_by(column_name, ascending=None, nulls_first=None, operator=None)

      Refine the order by adding another order definition to break the
      tie.

      Parameters:
         * **column_name** (*str*) -- name of the column to order the
           GreenplumPython DataFrame by

         * **ascending** (*bool** | **None*) -- Optional[Bool]: Define
           ascending of order, True = ASC / False = DESC

         * **nulls_first** (*bool** | **None*) -- Optional[bool]:
           Define if nulls will be ordered first or last, True = First
           / False = Last

         * **operator** (*str** | **None*) -- Optional[str]: Define
           the order with the operator. **Can't be combined with
           ascending.**

      Returns:
         "DataFrame" ordered by the given arguments

      Return type:
         DataFrameOrdering

      -[ Example ]-

         >>> rows = [(1, 2), (1, 3), (2, 2), (3, 1), (3, 4)]
         >>> t = db.create_dataframe(rows=rows, column_names=["id", "num"])
         >>> ret = t.order_by("id").order_by("num", ascending=False)[:5]
         >>> t.order_by("id").order_by("num", ascending=False)[:]
         ----------
          id | num
         ----+-----
           1 |   3
           1 |   2
           2 |   2
           3 |   4
           3 |   1
         ----------
         (5 rows)
```

### <a id="op"></a>Operator and Indexes

```
Operators and Indexes
*********************

module:: greenplumpython

Indexes are essential for fast data searching.

With indexes, you can retrieve rows by scanning the index,
rather than the entire dataframe. As a result, when the dataframe is
large, the amount of data to be scanned is typically much smaller with
an index.

In pandas, a "DataFrame" or "Series" can have only one index. This
means that you can do index scan based on one column. While for other
columns, you will have to go through all rows. This can be rather
inefficient.

Backed by database systems, GreenplumPython overcomes this limitation
by allowing the creation of

* multiple indexes, each for one set of columns, and

* multiple types of indexes for same set of columns, each for one
  order.

In this way, you can search a GreenplumPython's dataframe with index
scan, on more than one column set in more than one order.

For example, a dataframe containing AI-generated embeddings may
contain

* a column of IDs and

* a column of vectors.

You can search for embeddings by either IDs or vectors using index scan
after creating an index on the ID column and another index on the
vector column.

As another example, suppose you want to search for Approximate Nearest
Neighbors for a given vector based on not only cosine similarity, but
also L_2 distance. You can create two indexes on the vector column,
each for one similarity metric.

How to search a dataframe with index is defined by a set of operators
on the indexed columns. For example, when scanning a B-tree index,
relational operators, such as ">", "<", and "=", are required for
comparing two values. These operators are encapsulated as an operator
class. Different data types have different operator classes for an
index. For example, integers and floats are compared in different
ways. Even for the same data type, you can change how two values are
compared by changing the operator class.

Since indexes depend on operators to work, to use index scan, you need
to specify the filering predicate in the "[]" operator and "where()"
with operators when doing comparison or computing similarity. To ease
the use of operators in database,

* for Python's built-in operators, you map it to the database operators
  of the same name, and

* for others that do not have a built-in equivalence, you can use the
  "operator()" function to map a database operator to a Python
  "Callable". Calling the Python function will apply the operator.

class op.Operator

   Bases: "object"

   Represents an operator in database.

   As a Python object, an "Operator" can be called like a function.
   This is because unlike SQL, Python does not support defining new
   operators.

   When an "Operator" is called, the corresponding operator in
   database will be applied.

op.operator(name, schema=None)

   Get access to a predefined "Operator" in database.

   Parameters:
      * **name** (*str*) -- Name of the operator.

      * **schema** (*str** | **None*) -- Schema (a.k.a. namespace) of
        the operator in database.

   Return type:
      *Operator*

   Returns
      An "Operator" that is "Callable". When the "Operator" is called,
      the corresponding database operator will be applied.
```

### <a id="embedding"></a>Embedding

```
Embedding
*********

class experimental.embedding.Embedding

   Bases: "object"

   Embeddings provide a compact and meaningful representation of
   objects in a numerical vector space. They capture the semantic
   relationships between objects.

   This class enables users to search unstructured data based on
   semantic similarity and to leverage the power of the vector index
   scan.

   create_index(column, model_name, embedding_dimension=None, method='hnsw')

      Generate embeddings and create index for a column of
      unstructured data.

      This include

      * texts,

      * images, or

      * videos, etc.

      This enables searching unstructured data based on semantic
      similarity, That is, whether they mean or contain similar
      things.

      For better efficiency, the generated embeddings is stored in a
      column-oriented approach, i.e., separated from the input
      DataFrame. The input DataFrame must have a **unique key** to
      identify the tuples in the search results.

      Parameters:
         * **column** (*str*) -- name of column to create index on.

         * **model_name** (*str*) -- name of model to generate
           embedding.

         * **embedding_dimension** (*int** | **None*) -- dimension of
           the embedding.

         * **method** (*Literal**[**'ivfflat'**, **'hnsw'**] **|
           **None*) -- name of the index access method (i.e. index
           type) in pgvector.

      Returns:
         Dataframe with target column indexed based on embeddings.

      Return type:
         *DataFrame*

      -[ Example ]-

      Refer to Generating, Indexing and Searching Embeddings
      (Experimental) for more details.

   search(column, query, top_k)

      Searche unstructured data based on semantic similarity on
      embeddings.

      Parameters:
         * **column** (*str*) -- name of column to search

         * **query** (*Any*) -- content to be searched

         * **top_k** (*int*) -- number of most similar results
           requested

      Returns:
         Dataframe with the top k most similar results in the *column*
         of *query*.

      Return type:
         *DataFrame*

      -[ Example ]-

      Refer to Generating, Indexing and Searching Embeddings
      (Experimental) for more details.
```

### <a id="pandas"></a>Pandas-Compatible DataFrame

This package supports pandas compatible API which involves Dataframe.

This package contains classes and functions having same names and parameters as the equivalence in pandas to provide a Data Scientist familiar syntax. At the same time, its DataFrame has same specifications as GreenplumPython DataFrame, which means: Data is located and manipulated on a remote database system.

To use this interface, do simply as follow:

```
import greenplumpython.pandas as pd
```

Note: This package contains fewer functions than GreenplumPython DataFrame, it is easy to convert to it.

```
Pandas-Compatible DataFrame
***************************

This package supports pandas compatible API which involves
"Dataframe".

This package contains classes and functions having same names and
parameters as the equivalence in pandas to provide a Data Scientist
familiar syntax. And at the same time, its DataFrame has same
specifications as GreenplumPython DataFrame, which means: Data is
located and manipulated on a remote database system.

To use this interface, do simply as follow:

   import greenplumpython.pandas as pd

N.B.: This package contains fewer functions than GreenplumPython
DataFrame, it is easy to convert to it.

class pandas.dataframe.DataFrame

   Bases: "object"

   Representation of Pandas-Compatible DataFrame object.

   to_sql(name, con, schema=None, if_exists='fail', index=False, index_label=None, chunksize=None, dtype=None, method=None)

      Write records stored in a DataFrame to a SQL database.

      Tables in database can be newly created, appended to, or
      overwritten.

      This aligns with the function pandas.DataFrame.to_sql().

      Parameters:
         * **con** (*str*) -- str: URI of database connection

         * **name** (*str*)

         * **schema** (*str** | **None*)

         * **if_exists** (*Literal**[**'fail'**, **'replace'**,
           **'append'**]*)

         * **index** (*bool*)

         * **index_label** (*str** | **List**[**str**]*)

         * **chunksize** (*int** | **None*)

         * **dtype** (*Dict**[**str**, **type**] **| **None*)

         * **method** (*Literal**[**None**, **'multi'**]*)

      Returns:
         Number of rows affected by this function.

      Return type:
         int

      -[ Example ]-

         >>> cursor.execute("DROP TABLE IF EXISTS test_to_sql")
         >>> pd_df = pd.read_sql('SELECT unnest(ARRAY[1,2,3]) AS "a",unnest(ARRAY[1,2,3]) AS "b"', con)
         >>> pd_df.to_sql(name="test_to_sql", con=con)
         3
         >>> pd.read_sql("SELECT * FROM test_to_sql", con=con).sort_values("a")
         -------
          a | b
         ---+---
          1 | 1
          2 | 2
          3 | 3
         -------
         (3 rows)

   to_native()

      Convert a pandas-compatible "DataFrame" to a native "Dataframe".

      Returns:
         a native:class:*~dataframe.Dataframe*.

      Return type:
         *DataFrame*

   sort_values(by, axis=0, ascending=True, inplace=False, kind='quicksort', na_position='last', ignore_index=True, key=None)

      Sort by the values along columns.

      This aligns with the function pandas.DataFrame.sort_values().

      Returns:
         "Dataframe" order by the given arguments.

      Return type:
         "Dataframe"

      Parameters:
         * **by** (*str** | **List**[**str**]*)

         * **axis** (*int*)

         * **ascending** (*bool** | **list**[**bool**] **|
           **tuple**[**bool**, **...**]*)

         * **inplace** (*bool*)

         * **kind** (*Literal**[**'quicksort'**, **'mergesort'**,
           **'heapsort'**, **'stable'**]*)

         * **na_position** (*Literal**[**'first'**, **'last'**]*)

         * **ignore_index** (*bool*)

         * **key** (*Callable**[**[**Any**]**, **None**] **| **None*)

      -[ Example ]-

         >>> pd_df = pd.read_sql('SELECT unnest(ARRAY[3, 1, 2]) AS "id",unnest(ARRAY[1,2,3]) AS "b"', con)
         >>> pd_df.sort_values(["id"])
         --------
          id | b
         ----+---
           1 | 2
           2 | 3
           3 | 1
         --------
         (3 rows)

   drop_duplicates(subset=None, keep='first', inplace=False, ignore_index=True)

      Return DataFrame with duplicate rows removed.

      This aligns with the function
      pandas.DataFrame.drop_duplicates().

      Returns:
         "Dataframe" with duplicates removed.

      Return type:
         "Dataframe"

      Parameters:
         * **subset** (*str** | **List**[**str**] **| **None*)

         * **keep** (*Literal**[**'first'**, **'last'**, **False**]*)

         * **inplace** (*bool*)

         * **ignore_index** (*bool*)

      -[ Example ]-

         >>> students = [("alice", 18), ("bob", 19), ("bob", 19)]
         >>> cursor.execute("DROP TABLE IF EXISTS student")
         >>> df = db.create_dataframe(rows=students, column_names=["name", "age"]).save_as("student", column_names=["name", "age"])
         >>> student = pd.read_sql("SELECT * FROM student", con)
         >>> student.drop_duplicates(subset=["name", "age"]).sort_values("name")
         -------------
          name  | age
         -------+-----
          alice |  18
          bob   |  19
         -------------
         (2 rows)
         >>> cursor.execute("DROP TABLE IF EXISTS student")

   merge(right, how='inner', on=None, left_on=None, right_on=None, left_index=False, right_index=False, sort=False, suffixes='', copy=True, indicator=False, validate=None)

      Join the current "DataFrame" with another using the given
      arguments.

      N.B: This function can't handle yet automatically suffixes when
      having the same column names on both sides.

      This aligns with the function pandas.DataFrame.merge().

      Returns:
         "DataFrame" of the two merged class:*DataFrame*.

      Return type:
         "Dataframe"

      Parameters:
         * **right** (*DataFrame*)

         * **how** (*Literal**[**'left'**, **'right'**, **'outer'**,
           **'inner'**, **'cross'**]*)

         * **on** (*str** | **List**[**str**]*)

         * **left_on** (*str*)

         * **right_on** (*str*)

         * **left_index** (*bool*)

         * **right_index** (*bool*)

         * **sort** (*bool*)

         * **suffixes** (*str*)

         * **copy** (*bool*)

         * **indicator** (*bool*)

         * **validate** (*str** | **None*)

      -[ Example ]-

         >>> students = [("alice", 18), ("bob", 19), ("carol", 19)]
         >>> cursor.execute("DROP TABLE IF EXISTS student_1")
         >>> cursor.execute("DROP TABLE IF EXISTS student_2")
         >>> df_1 = db.create_dataframe(rows=students, column_names=["name", "age"]).save_as("student_1", column_names=["name_1", "age_1"])
         >>> df_2 = db.create_dataframe(rows=students, column_names=["name", "age"]).save_as("student_2", column_names=["name_2", "age_2"])
         >>> student_1 = pd.read_sql("SELECT * FROM student_1", con)
         >>> student_2 = pd.read_sql("SELECT * FROM student_2", con)
         >>> student_1.merge(
         ...        student_2,
         ...        how="inner",
         ...        left_on="age_1",
         ...        right_on="age_2",
         ...    ).sort_values(["name_1", "name_2"])
         ---------------------------------
          name_1 | age_1 | name_2 | age_2
         --------+-------+--------+-------
         alice  |    18 | alice  |    18
         bob    |    19 | bob    |    19
         bob    |    19 | carol  |    19
         carol  |    19 | bob    |    19
         carol  |    19 | carol  |    19
         ---------------------------------
         (5 rows)
         >>> cursor.execute("DROP TABLE IF EXISTS student_1")
         >>> cursor.execute("DROP TABLE IF EXISTS student_2")

   head(n)

      Return the first n unordered rows.

      Returns:
         The first n unordered rows of
         class:*~pandas.dataframe.DataFrame*.

      Return type:
         "Dataframe"

      Parameters:
         **n** (*int*)

pandas.dataframe.read_sql(sql, con, index_col=None, coerce_float=True, params=None, parse_dates=None, columns=None, chunksize=None)

   Read SQL query or database table into a "DataFrame".

   This aligns with the function pandas.read_sql().

   Parameters:
      * **con** (*str*) -- str: URI of database connection

      * **sql** (*str*)

      * **index_col** (*str** | **list**[**str**]*)

      * **coerce_float** (*bool*)

      * **params** (*List**[**str**] **| **None*)

      * **parse_dates** (*List**[**str**] **| **None*)

      * **columns** (*list**[**str**] **| **None*)

      * **chunksize** (*int** | **None*)

   Returns:
      "Dataframe" from SQL.

   Return type:
      "Dataframe"

   -[ Example ]-

      >>> cursor.execute("DROP TABLE IF EXISTS test_read_sql")
      >>> columns = {"a": [1, 2, 3], "b": [1, 2, 3]}
      >>> df = db.create_dataframe(columns=columns).save_as("test_read_sql", column_names=["a", "b"])
      >>> pd.read_sql("SELECT * FROM test_read_sql", con).sort_values("a")
      -------
       a | b
      ---+---
       1 | 1
       2 | 2
       3 | 3
      -------
      (3 rows)
      >>> pd.read_sql('SELECT unnest(ARRAY[1, 2, 3]) AS "a",unnest(ARRAY[1,2,3]) AS "b"', con).sort_values("a")
      -------
       a | b
      ---+---
       1 | 1
       2 | 2
       3 | 3
      -------
      (3 rows)
      >>> cursor.execute("DROP TABLE IF EXISTS test_read_sql")
```

### <a id="conf"></a>Configuration

Global configurations for GreenplumPython.

```
config.print_sql: bool = False

   Enable this to display the SQL query sent by GreenplumPython to
   Database behind each command.
```
