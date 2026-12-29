# Verify Armory Java dependencies

Use JDK 17, Maven, the Mojo CLI, protoc 33.4 and protoc-gen-grpc-java.
From a matching Mojo checkout, install the consolidated runtime in your
local Maven repository with `mvn -f java/pom.xml install`. Armory uses
`org.mojolang.mojo:mojo:0.1.1`.

Run the following from the Armory repository root to compile the current
Protobuf messages and gRPC stubs against the versions in both POM files.
Using a fresh directory keeps generation separate from the checked-in
Java clients and intermediate Protobuf files.

```sh
(
  set -eu
  work=$(mktemp -d)
  mkdir "$work/java"
  cp -R mojo package.mojo pom.xml "$work/"
  cp java/pom.xml "$work/java/"
  cd "$work"
  mojo build -t java .
  test -f java/src/main/java/io/ncraft/armory/auth/v1/AuthingGrpc.java
  mvn package
)
```

The checked-in Java snapshot still references retired Protobuf descriptors.
Its Feign clients also need a missing configuration class and response
imports. The dependency check above covers the current IDL and gRPC API
only. The legacy clients are outside this check.
