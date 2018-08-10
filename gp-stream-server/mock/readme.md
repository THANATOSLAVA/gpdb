**show help**
```bash
./main.py [kafka | file | pg] -h
```

**file target**

```bash
./main.py file -h
usage: main.py file [-h] [-s SEED] [-n NUMBER] [-l LINE] [-o OUTPUT]
                    [-d DELIMITER] [-f {json,text,avro,ddl}]
                    source

positional arguments:
  source                file name of attribute defination

optional arguments:
  -h, --help            show this help message and exit
  -s SEED, --seed SEED  seed number
  -n NUMBER, --number NUMBER
                        number of record to create
  -l LINE, --line LINE  line ending prefix if format is text
  -o OUTPUT, --output OUTPUT
                        destnatin file name
  -d DELIMITER, --delimiter DELIMITER
                        column delimiter for text
  -f {json,text,avro,ddl}, --format {json,text,avro,ddl}
```

**Kafka target**

```bash
./main.py kafka -h
usage: main.py kafka [-h] [-s SEED] [-n NUMBER] [-b BROKERS] -t TOPIC
                     [-r REGISTRY] [-d DELIMITER] [-f {json,text,avro,ddl}]
                     source

positional arguments:
  source                file name of attribute defination

optional arguments:
  -h, --help            show this help message and exit
  -s SEED, --seed SEED  seed number
  -n NUMBER, --number NUMBER
                        number of record to create
  -b BROKERS, --brokers BROKERS
                        broker address list
  -t TOPIC, --topic TOPIC
                        topic name
  -r REGISTRY, --registry REGISTRY
                        schema.registry.url
  -d DELIMITER, --delimiter DELIMITER
                        column delimiter for text
  -f {json,text,avro,ddl}, --format {json,text,avro,ddl}
```

**pg target**

```bash
./main.py pg --help
usage: main.py pg [--help] [-s SEED] [-n NUMBER] [-h HOST] [-p PORT] [-u USER]
                  [-w PASSWORD] [-d DATABASE] [-S SCHEMA] [-t TABLE]
                  source

positional arguments:
  source                file name of attribute defination

optional arguments:
  --help                show this help message and exit
  -s SEED, --seed SEED  seed number
  -n NUMBER, --number NUMBER
                        number of record to create
  -h HOST, --host HOST  pg/gp host address
  -p PORT, --port PORT  pg/gp port
  -u USER, --user USER  pg/gp user
  -w PASSWORD, --password PASSWORD
                        user password
  -d DATABASE, --database DATABASE
                        database to use
  -S SCHEMA, --schema SCHEMA
                        schema to use
  -t TABLE, --table TABLE
                        table to use
```

**Run with docker**

```bash
docker build -t mycock .
docker run --rm -v `pwd`/test:/root/test mymock -h
```

**sampe data defination**

```
attr_name:fake_function_name
```

`fake_function_name` can be omitted if it is the same as attr_name.

