from Generator import data_generater_builder
import avro.schema
import confluent_kafka.avro
from avro.datafile import DataFileWriter
from avro.io import DatumWriter
from Writer import BuildWriter
import sys, os.path
import base64

def dumpjson(w, g, ending = "\n"):
    o = g.generate()
    while o:
        w.write(o.getjson(), ending)
        o = g.generate()


def dumptext(w, g, delimiter, ending="\n"):
    o = g.generate()
    while o:
        w.write(o.getdelimited(delimiter), ending)
        o = g.generate()

def dumpavro_tofile(args, g):
    o = g.generate()
    name = os.path.basename(args.source)
    avsc = o.getavsc(name)

    schema = avro.schema.parse(avsc)
    writer = DataFileWriter(open(args.output, "w"),
                            DatumWriter(),
                            schema,
                            codec="deflate")
    while(o):
        writer.append(o)
        o = g.generate()
    writer.close()

def dumpavro_tokafka(args, g):
    o = g.generate()
    avsc = o.getavsc(args.topic)
    producer = confluent_kafka.avro.AvroProducer(
        {
            'api.version.request': True,
            'compression.codec': 'gzip',
            'default.topic.config': {'request.required.acks': 1},
            'bootstrap.servers': args.brokers,
            'schema.registry.url': args.registry,
        },
        default_key_schema=avro.schema.parse('{"type": "string"}'),
        default_value_schema=avro.schema.parse(avsc)
    )
    while (o):
        k = base64.encodestring(str(o)) if args.key else ""
        producer.produce(topic=args.topic, value=o, key = k)
        o = g.generate()
    producer.flush()

def dumpddl(w, g, args):
    o = g.generate()

    w.write(o.getddl(args.source))


def filedump(args):
    g = data_generater_builder(args.source, args.seed, args.number, args.repeat)
    if args.format == "avro":
        if args.output == "-":
            sys.stderr.write("avro can't write to stdout")
            sys.exit(-1)
        dumpavro_tofile(args, g)
        return

    w = BuildWriter(args)
    if args.format == "json":
        dumpjson(w, g)
    elif args.format == "text":
        ending = args.line + "\n" if args.line else "\n"
        dumptext(w, g, args.delimiter, ending)
    elif args.format == "ddl":
        dumpddl(w, g, args)
    else:
        pass
    w.flush()

def kafkadump(args):
    g = data_generater_builder(args.source, args.seed, args.number, args.repeat)
    if args.format == "avro":
        dumpavro_tokafka(args, g)
        return

    w = BuildWriter(args)
    if args.format == "json":
        dumpjson(w, g)
    elif args.format == "text":
        dumptext(w, g, args.delimiter)
    else:
        pass
    w.flush()

def pgdump(args):
    g = data_generater_builder(args.source, args.seed, args.number, args.repeat)
    w = BuildWriter(args)
    o = g.generate()
    while o:
        w.write(o)
        o = g.generate()
    w.flush()

def gpssdump(args):
    g = data_generater_builder(args.source, args.seed, args.number, args.repeat)
    w = BuildWriter(args)
    d = []
    count = 1024
    o = g.generate()
    while o:
        d.append(o)
        o = g.generate()
        if len(d) == count:
            w.writeN(d)
            d = []
    if d:
        w.writeN(d)
    w.flush()