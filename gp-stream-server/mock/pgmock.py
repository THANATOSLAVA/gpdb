#!/usr/bin/env python

import sys
import argparse

from Target import filedump, kafkadump, pgdump, gpssdump

format_options = ['json','text','avro','ddl']


if __name__ == "__main__":
    parser = argparse.ArgumentParser()

    parent_parser = argparse.ArgumentParser(add_help=False)
    parent_parser.add_argument("-s", "--seed", type=int,
                        help="seed number", default=1)
    parent_parser.add_argument("-R", "--repeat", action='store_true',
                               help="repeat same content", default=False)
    parent_parser.add_argument("-n", "--number", type=int,
                        help="number of record to create", default=1)
    parent_parser.add_argument("source", help="file name of attribute defination")


    subparsers = parser.add_subparsers(help='target parser', dest="target")
    filetarget  = subparsers.add_parser('file', parents=[parent_parser],help="file target",
                                        conflict_handler='resolve')

    filetarget.add_argument("-l", "--line", type=str,
                        help="line ending prefix if format is text", default='')
    filetarget.add_argument("-o", "--output", type=str,
                        help="destnatin file name", default="-")
    filetarget.add_argument("-d", "--delimiter", type=str,
                              help="column delimiter for text", default='|')
    filetarget.add_argument("-f", "--format", type=str,
                               choices=format_options, default="json")

    pgtarget = subparsers.add_parser('pg',
                                     parents=[parent_parser],
                                     help="postgres target",
                                     conflict_handler='resolve')

    pgtarget.add_argument("-h", "--host", help="pg/gp host address", default="localhost")
    pgtarget.add_argument("-p", "--port", help="pg/gp port", type=int, default=5432)
    pgtarget.add_argument("-u", "--user", help="pg/gp user", default="gpadmin")
    pgtarget.add_argument("-w", "--password", help="user password")
    pgtarget.add_argument("-d", "--database", help="database to use", default="gpadmin")
    pgtarget.add_argument("-S", "--schema", help="schema to use", default="public")
    pgtarget.add_argument("-t", "--table", help="table to use")


    kafkatarget = subparsers.add_parser('kafka', parents=[parent_parser], help="kafka target")
    kafkatarget.add_argument("-b","--brokers", help="broker address list", default="localhost")
    kafkatarget.add_argument("-t", "--topic", help="topic name", required=True)
    kafkatarget.add_argument("-r", "--registry", help = "schema.registry.url")
    kafkatarget.add_argument("-d", "--delimiter", type=str,
                              help="column delimiter for text", default='|')
    kafkatarget.add_argument("-f", "--format", type=str,
                               choices=format_options, default="json")
    parent_parser.add_argument("-k", "--key", action='store_true',
                               help="generate key", default=False)

    gpsstarget = subparsers.add_parser('gpss', parents=[parent_parser], help="gpss target",
                                       conflict_handler='resolve')
    gpsstarget.add_argument("-h", "--host", help="greenplum host address", default="localhost")
    gpsstarget.add_argument("-p", "--port", help="greenplum port", type=int, default=8080)
    gpsstarget.add_argument("-H", "--gpsshost", help="gpss host address", default="localhost")
    gpsstarget.add_argument("-P", "--gpssport", help="gpss port", type=int, default=8080)
    gpsstarget.add_argument("-u", "--user", help="pg/gp user", default="gpadmin")
    gpsstarget.add_argument("-w", "--password", help="user password")
    gpsstarget.add_argument("-d", "--database", help="database to use", default="gpadmin")
    gpsstarget.add_argument("-S", "--schema", help="schema to use", default="public")
    gpsstarget.add_argument("-t", "--table", help="table to use")

    args = parser.parse_args()

    if args.target == "file":
        filedump(args)
    elif args.target == "pg":
        pgdump(args)
    elif args.target == "kafka":
        kafkadump(args)
    elif args.target == "gpss":
        gpssdump(args)
    else:
        sys.exit(-1)


