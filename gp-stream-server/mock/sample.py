#!/usr/bin/env python


import random
import argparse

options = ['address',
           'random_number',
           'company',
           'currency_name',
           'time',
           'date',
           'month',
           'year',
           'day_of_week',
           'unix_time',
           'timezone',
           'file_name',
           'file_path',
           'ipv4',
           'ascii_company_email',
           'uri',
           'image_url',
           'ipv6',
           'url',
           'job',
           'paragraph',
           'password',
           'md5',
           'sha1',
           'uuid4',
           'pyint',
           'pyfloat'
           ]

def main(count, outputfile):
    r = random.SystemRandom()
    with (open(outputfile, "w")) as f:
        for i in range(count):
            print >>f,"col{0}:{1}".format(i+1, r.choice(options))

if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument("destfile", help="file name of attribute defination")
    parser.add_argument("-n", "--number", type=int,
                               help="number of columns", default=3)

    args = parser.parse_args()

    main(args.number, args.destfile)