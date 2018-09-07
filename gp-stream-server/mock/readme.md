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
There is a predefined content file called `emplay` in repo. You can run with it without volume.
`docker run --rm mymock gpss -H gpsshost -P 8000 -h mdw -p 5432 -u gpadmin -d test -S public -t employ -R -n 10000 employ`


**sampe data defination**

```
attr_name:fake_function_name
```

`fake_function_name` can be omitted if it is the same as attr_name.


**Create sample defination file**

```bash
python tools/sample.py -n 10 fname
```

