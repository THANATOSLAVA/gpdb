create external table protobuf_ret(id int, name text) location ('file://bbbe57e02e64/home/gpadmin/protobuf_int_string.bin') format 'custom' (formatter='protobuf_in');
