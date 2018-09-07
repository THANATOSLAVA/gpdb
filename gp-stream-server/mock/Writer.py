from confluent_kafka import Producer
import psycopg2
import sys
import grpc
import data_pb2
import gpss_pb2, gpss_pb2_grpc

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
    if args.target == "gpss":
        return gpssWriter(args.gpsshost, args.gpssport,args.host, args.port, args.user, args.password,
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

class gpssWriter(Writer):
    def __init__(self,gpsshost, gpssport, host, port, user, password, database, schema, table):
        self.__channel = grpc.insecure_channel('{0}:{1}'.format(gpsshost,gpssport))
        self.__stub = gpss_pb2_grpc.GpssStub(self.__channel)
        self.__session = self.__stub.Connect(gpss_pb2.ConnectRequest(Host=host,
                                                              Username=user,
                                                              Port=port,
                                                              DB=database))
        self.__opened = False
        self.schema = schema
        self.table = table

    def write(self,data, newline=""):
        if not self.__opened:
            self.__stub.Open(gpss_pb2.OpenRequest(Session=self.__session,
                                                    SchemaName=self.schema,
                                                    TableName=self.table,
                                                    InsertOption=gpss_pb2.InsertOption(
                                                        InsertColumns=data.keys(),
                                                        )
                                                    )
                         )
            self.__opened = True
        r = data_pb2.Row()
        for i in data.keys():
            c = r.Columns.add()
            v = data.get(i)
            t = type(v)
            if t is str or t is unicode:
                c.StringValue = v
            elif t is int:
                c.Int32Value = v
            elif t is float:
                c.Float32Value = v
            else:
                c.StringValue = v

        self.__stub.Write(gpss_pb2.WriteRequest(Session=self.__session,
                                                Rows=[gpss_pb2.RowData(Data=r.SerializeToString())]))

    def writeN(self,dataarray, newline=""):
        if not self.__opened:
            self.__stub.Open(gpss_pb2.OpenRequest(Session=self.__session,
                                                    SchemaName=self.schema,
                                                    TableName=self.table,
                                                    InsertOption=gpss_pb2.InsertOption(
                                                        InsertColumns=dataarray[0].keys(),
                                                        )
                                                    )
                         )
            self.__opened = True
        rows = []
        for data in dataarray:
            r = data_pb2.Row()
            for i in data.keys():
                c = r.Columns.add()
                v = data.get(i)
                t = type(v)
                if t is str or t is unicode:
                    c.StringValue = v
                elif t is int:
                    c.Int32Value = v
                elif t is float:
                    c.Float32Value = v
                else:
                    c.StringValue = v
            rows.append(gpss_pb2.RowData(Data=r.SerializeToString()))

        self.__stub.Write(gpss_pb2.WriteRequest(Session=self.__session,
                                                Rows=rows))



    def __del__(self):
        try:
            if self.__stub:
                result = self.__stub.Close(gpss_pb2.CloseRequest(session=self.__session))
                self.__stub.Disconnect(self.__session)
            if self.__channel:
                self.__channel.close()
        except:
            pass

    def flush(self):
        pass