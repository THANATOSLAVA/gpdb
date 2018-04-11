This folder contains maven project to build the java protocol code.
Copy proto files from gpss/proto/ to gpss/proto-java/src/main/proto before building the jar.
To build the jar, run
```
mvn install
```
Final jar is located at gpss/proto-java/target/gpic_rpc-*-jar-with-dependencies.jar
Use this in GPIC project.