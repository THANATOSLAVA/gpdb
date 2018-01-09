# pbgen
JSON text file -> Protocol buffer formatter binary file conversion

## Usage
    pbgen input output

## JSON format

JSON can be directly mapped to protocol buffer format, see [official doc](https://developers.google.com/protocol-buffers/docs/proto3#json) for more information.

Protocol buffer definition can be found in proto folder.<br/>
The JSON text file can contain multiple JSON objects. Then each object will be convert to one protobuf row.
