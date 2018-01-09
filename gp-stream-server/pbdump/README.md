# pbdump
Protocol buffer formatter binary file -> JSON text file conversion

## Usage
    pbdump input output

## Binary format

The protocol buffer formatter binary file follows format:<br/>
order is little endian

file = message [message]*<br/>
message = magic length data<br/>
magic: 0x12345678<br/>
length: 4-bytes int<br/>
data: protocol buffer encoded row data, definition can be found in proto folder.


