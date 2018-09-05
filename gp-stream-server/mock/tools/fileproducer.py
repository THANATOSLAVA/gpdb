from confluent_kafka import Producer
import argparse

def delivery_report(err, msg):
    """ Called once for each message produced to indicate delivery result.
        Triggered by poll() or flush(). """
    if err is not None:
        print('Message delivery failed: {}'.format(err))
    else:
        print('Message delivered to {} [{}]'.format(msg.topic(), msg.partition()))


def main(args):
    p = Producer({'bootstrap.servers': args.brokers})

    for i in args.files:
        c = open(i, 'rb').read()
        p.produce(args.topic, c, callback=delivery_report)
        p.poll(0)

    p.flush()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("files", nargs='*', help="files to send")
    parser.add_argument("-t", "--topic", type=str,
                        help="topic", default="default")
    parser.add_argument("-b","--brokers", help="broker address list", default="localhost")
    args = parser.parse_args()
    main(args)
