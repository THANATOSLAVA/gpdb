from faker import Faker
from jinja2 import Template

import json


class Attr:
    def __init__(self, n, t):
        self.name = n
        self.type = t

avsc_tmp = """{
    "type": "record", "name": "{{ name }}",
     "fields":
     [
        {{ items }}
     ]
}"""

sql_tmp = """create table "{{ name }}" (
    {{ columns }}
) distributed randomly;
"""


def avro_type(typestr):
    t = type(typestr)
    if t is str or t is unicode:
        return "string"
    elif t is int:
        return "long"
    elif t is float:
        return "double"
    else:
        return "string"

def db_type(typestr):
    t = type(typestr)
    if t is str or t is unicode:
        return "text"
    elif t is int:
        return "long"
    elif t is float:
        return "float"
    else:
        return "string"


class Data(dict):
    def getjson(self):
        return json.dumps(self)

    def getdelimited(self, delimiter):
        return delimiter.join([str(i) for i in self.values()])

    def getavsc(self, name):
        tmpstr = r'{{"name": "{0}", "type": "{1}"}}'
        avro_arrt_list = [Attr(i, avro_type(self.get(i))) for i in self.keys()]
        itemstr = ",\n".join([tmpstr.format(i.name, i.type) for i in avro_arrt_list])

        template = Template(avsc_tmp)
        return template.render(name=name, items=itemstr)

    def getddl(self, name):
        tmpstr = r'"{0}" {1}'
        db_arrt_list = [Attr(i, db_type(self.get(i))) for i in self.keys()]
        itemstr = ",\n".join([tmpstr.format(i.name, i.type) for i in db_arrt_list])

        template = Template(sql_tmp)
        return template.render(name=name, columns=itemstr)

class DataGenerator (dict):
    def __init__(self, count, repeat=False):
        self.__total = count
        self.__generated = 0
        self.__repeat = repeat
        self.__cached = None
        super(dict, self).__init__()

    def generate(self):
        if self.__repeat:
            if not self.__cached:
                self.__cached = Data()
                for k in self.keys(): self.__cached[k] = self[k]()
            if self.__total > self.__generated:
                self.__generated = self.__generated + 1
                return self.__cached
            else:
                return None
        else:
            ret = Data()
            if self.__total > self.__generated:
                for k in self.keys(): ret[k] = self[k]()
                self.__generated = self.__generated + 1
                return ret
            else:
                return None
    def reset(self):
        self.__generated = 0
        self.__cached = None

def data_generater_builder(objfile, seednum, count, repeat):
    f = Faker()
    f.seed(seednum)
    g = DataGenerator(count, repeat)
    with open(objfile) as d:
        for i in d.readlines():
            words = i.strip().split(":")
            attr = words[0]
            methodname = words[1] if len(words) > 1 else words[0]
            g[attr] = getattr(f,methodname)
    return g
