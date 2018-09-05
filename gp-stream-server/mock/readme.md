**Install**

```bash
pip install -r requirements.txt
```

**show help**

```bash
./pgmock.py [kafka | file | pg] -h
```

**file target**

```bash
./pgmock.py file -h
```

**Kafka target**

```bash
./pgmock.py kafka -h
```

**pg target**

```bash
./pgmock.py pg --help
```

**Run with docker**

```bash
docker build -t mymock .
docker run --rm -v `pwd`/test:/root/test mymock -h
```

**sampe data defination**

```
attr_name:fake_function_name
```

`fake_function_name` can be omitted if it is the same as attr_name.

**Create sample defination file**

```bash
python tools/sample.py -n 10 fname
```

