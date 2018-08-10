from confluent_kafka import Producer
import psycopg2
import sys

class Writer:
    def write(self,data, newline=""): raise NotImplementedError
    def flush(self): raise NotImplementedError


def BuildWriter(args):
    if args.target == "kafka":
        return KafkaWriter(args.brokers, args.topic)
    if args.target == "file":
        return FileWriter(args.output)
    if args.target == "pg":
        return PGSimpleWriter(args.host, args.port, args.user, args.password,
                              args.database, args.schema, args.table)

class FileWriter(Writer):
    def __init__(self, dest):
        if dest == "-":
            self.f = sys.stdout
        else:
            self.f = open(dest, "w")
    def write(self,data,newline=""):
        self.f.write(data)
        if newline:
            self.f.write(newline)
    def flush(self):
        if self.f == sys.stdout:
            return
        else:
            self.f.close()

def delivery_report(err, msg):
    """ Called once for each message produced to indicate delivery result.
        Triggered by poll() or flush(). """
    if err is not None:
        print('Message delivery failed: {}'.format(err))
    else:
        print('Message delivered to {} [{}]'.format(msg.topic(), msg.partition()))


class KafkaWriter(Writer):
    def __init__(self, broker, topic):
        self.p = Producer({'bootstrap.servers': broker})
        self.topic = topic
    def write(self,data,newline=""):
        # newline is ignored by kafka writer
        self.p.poll(0)
        self.p.produce(self.topic, data, callback=delivery_report)
    def flush(self):
        self.p.flush()

class PGSimpleWriter(Writer):
    def __init__(self, host, port, user, password, database, schema, table):
        constr = "dbname={database} user={user} host={host} password={password}".format(
            database = database,
            host = host,
            user = user,
            password = password,
            port = port
        )
        self.conn = psycopg2.connect(constr)
        self.schema = schema
        self.table = table
        self.cur = self.conn.cursor()
        self.inited = False

    def write(self,data,newline=""):
        # https://www.dataquest.io/blog/loading-data-into-postgres/
        if not self.inited:
            self.collist = data.keys()
            holderlist = ["%s" for i in self.collist]
            cols = ",".join(self.collist)
            holders = ",".join(holderlist)
            self.insert_query = "INSERT INTO {0} ({cols}) values ({holders})".format(self.table,
                                                                                     cols = cols,
                                                                                     holders = holders)
            self.inited = True
        values = [data.get(i) for i in self.collist]
        self.cur.execute(self.insert_query, values)

    def flush(self):
        self.conn.commit()