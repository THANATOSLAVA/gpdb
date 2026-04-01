#!/usr/bin/env python

"""
Very simple HTTP server in python.
Usage::
    ./dummyHTTPServer.py [<port>]
Send a GET request::
    curl http://localhost
Send a HEAD request::
    curl -I http://localhost
Send a POST request::
    curl -d "foo=bar&bin=baz" http://localhost
"""

from BaseHTTPServer import BaseHTTPRequestHandler, HTTPServer
import SocketServer
import getopt
import sys
import os
import ssl

help_msg = '''./dummyHTTPServer.py 
[-h] | [-p (--port=) <port>][-f (--filename=) <filename>][-s][-t(--type=)<S|PARAM_S|Dump_Server>]
Options:
    -h : print this help info
    -p --port=: http listen port
    -f --filename=: content filename path
    -t --type=: Common_Server(S) | Parameter_Server(PARAM_S) | Dump_Server
    -s: use ssl connection
    '''
filename = "data/s3httptest.conf"
class S(BaseHTTPRequestHandler):

    def _set_headers(self,length = 0):
        self.send_response(200)
        self.send_header('Content-type', 'text/plain')
        self.send_header('Content-Length', length)
        self.end_headers()

    def do_GET(self):
        self._set_headers(11)
        self.wfile.write('Pong to GET')

    def do_HEAD(self):
        self._set_headers()

    def do_PUT(self):
        # Just bounce the request back
        print "----- SOMETHING WAS PUT ------"
        print self.headers
        length = int(self.headers['Content-Length'])
        content = self.rfile.read(length)
        self._set_headers(length)
        self.wfile.write(content)

    def do_POST(self):
        # Just bounce the request back
        print "----- SOMETHING WAS POST ------"
        print self.headers
        length = int(self.headers['Content-Length'])
        content = self.rfile.read(length)
        self._set_headers(length)
        self.wfile.write(content)

    def do_DELETE(self):
        # Just bounce the request back
        print "----- SOMETHING WAS DELETED ------"
        print self.headers
        length = int(self.headers['Content-Length'])
        # content = self.rfile.read(length)
        self._set_headers(length)
        self.wfile.write("")

class Dump_Server(BaseHTTPRequestHandler):
    """Dump request method, path, headers, and body back in response body."""

    def _handle_any(self):
        lines = []
        lines.append("%s %s %s" % (self.command, self.path, self.request_version))
        lines.append(str(self.headers))

        body = b""
        if "Content-Length" in self.headers:
            length = int(self.headers["Content-Length"])
            body = self.rfile.read(length)
        elif self.headers.get("Transfer-Encoding", "").lower() == "chunked":
            body = self._read_chunked()

        head_part = "\r\n".join(lines).encode("utf-8")
        resp_body = head_part + body

        self.send_response(200)
        self.send_header("Content-Type", "application/octet-stream")
        self.send_header("Content-Length", len(resp_body))
        self.end_headers()
        self.wfile.write(resp_body)

    def _read_chunked(self):
        data = b""
        while True:
            size_str = self.rfile.readline().strip()
            chunk_size = int(size_str, 16)
            if chunk_size == 0:
                self.rfile.readline()  # trailing CRLF
                break
            data += self.rfile.read(chunk_size)
            self.rfile.readline()  # trailing CRLF after chunk
        return data

    do_GET = _handle_any
    do_POST = _handle_any
    do_PUT = _handle_any
    do_DELETE = _handle_any
    do_HEAD = _handle_any

class PARAM_S(BaseHTTPRequestHandler):
    def _set_headers(self,length = 0):
        self.send_response(200)
        self.send_header('Content-type', 'text/plain')
        self.send_header('Content-Length', length)
        self.end_headers()

    def _getcontent(self):
        content = ""
        if filename != "":
            try:
                with open(filename, 'r') as f:
                    content = f.read()
            except Exception:
                print "Can not open file:%s" % filename
        return content

    def do_GET(self):
        try:
            if self.headers['S3_Param_Req']:
                content = self._getcontent()
                self._set_headers(len(content))
                self.wfile.write(content)
            else:
                self._set_headers(0)
        except KeyError:
            print "Header missing S3_Param_Req"
            self._set_headers(0)

def run(server_class=HTTPServer, handler_class=S, port=8553, https=False):
    server_address = ('', port)
    handler_class.protocol_version = 'HTTP/1.1'
    httpd = server_class(server_address, handler_class)
    if https:
        datadir = os.getcwd()
        curdir = "./"
        while(curdir != "gpdb_src" and curdir != "gpdb"):
            datadir, curdir = os.path.split(datadir)
        datadir = os.path.join(datadir, curdir)
        datadir = os.path.join(datadir, "gpAux/gpdemo/datadirs/qddir/demoDataDir-1/")
        datadir += "/gpfdists/"
        keyfile = datadir + "server.key"
        certfile = datadir + "server.crt"
        httpd.socket = ssl.wrap_socket (httpd.socket,
            keyfile=keyfile,
            certfile=certfile, server_side=True)
    print 'Starting http server...'
    httpd.serve_forever()

if __name__ == "__main__":
    from sys import argv
    port = 8553
    servertype = "S"
    use_ssl = False
    try:
        opts, args = getopt.getopt(argv[1:],"hsp:f:t:",["--port=","--filename=", "--type="])
    except getopt.GetoptError:
        print help_msg
        sys.exit(2)
    for opt, arg in opts:
        if opt == '-h':
            print help_msg
            sys.exit(0)
        elif opt == '-s':
            use_ssl = True
        elif opt in ("-p", "--port"):
            port = int(arg)
        elif opt in ("-f", "--filename"):
            filename = arg
        elif opt in ("-t", "--type"):
            servertype = arg
    if servertype == "Common_Server":
        run(handler_class=S, port=port)
    elif servertype == "Dump_Server":
        run(handler_class=Dump_Server, port=port, https=use_ssl)
    else:
        run(handler_class=PARAM_S, port=port, https=use_ssl)

