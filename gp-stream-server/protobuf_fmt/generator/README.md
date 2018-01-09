# generator
Generate test data file for formatter

## How to generate testdata

go run generator.go conf.file data.file

## configuration
The content of config file is a json to describe the table schema and column size(string type).
	
### example

	{
		"schemas": [
		  {"name":"a","type":"int32"},
		  {"name":"b","type":"string"}
	  ],
	  "rowcount":10,
	  "textcolumnsizes":{
		  "b":200
	  }
	} 
    
Schemas block describes the table, it contains two columns a and b, column a is int32 and column b is string

Rowcount indicating the count of rows the generator will generate

The length of the string column must be set in textcolumnsizes block. Then generator will fill the text data by the length with  random chars. Non-string value will generate a random value and needn't be set in this block.
