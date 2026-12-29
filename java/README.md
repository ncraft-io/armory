# Armory Java clients

The checked-in clients retain the 39 HTTP methods of the legacy Authing,
File and Unitable APIs. Their Feign interfaces were last updated against
Armory commit `4066f119e615a1296d50e6576e773164b4b210fb`. The current IAM
service has replaced several of these routes, including login, activation
and password changes. Use the current IDL for new integrations.

## Build and test the checked-in clients

Use a JDK with Java 17 support (tested with JDK 21) and Maven. From the
matching Mojo checkout, install `org.mojolang.mojo:mojo:0.1.2` locally.

```sh
mvn -f java/pom.xml clean install
```

From the Armory root run `mvn clean verify`. The Feign tests use an in-process
transport. They parse the Spring MVC contracts, check request and response
serialization, and exercise the fallback factories. They require no server,
credentials or service registry.

## Reproduce the legacy Feign layer

Build the matching Mojo CLI from the Mojo repository's `go` directory with
`go build -o /path/to/mojo ./cmd/mojo` and put that binary on the PATH.
From the Armory root, extract just the matching IDL into a temporary directory.
This requires the historical commit in the local Git repository.

```sh
(
  set -eu
  work=$(mktemp -d)
  git archive 4066f119e615a1296d50e6576e773164b4b210fb package.mojo mojo > "$work/idl.tar"
  tar -xf "$work/idl.tar" -C "$work"
  mojo build -t feign -o "$PWD/java" "$work"
  mvn clean verify
)
```

The Feign manifest under `java/.mojo-generated` tracks the clients, fallback
factories, service constants and per-package configuration. Keep it with the
sources. Generating just `feign` leaves the existing Protobuf and gRPC files
in place.

## Check the current IDL separately

With protoc 33.4 and protoc-gen-grpc-java on the PATH, run the following
from the Armory root. The temporary build uses the same POMs and transport
tests without overwriting the legacy snapshot.

```sh
(
  set -eu
  work=$(mktemp -d)
  mkdir -p "$work/java/src"
  cp -R mojo package.mojo pom.xml "$work/"
  cp java/pom.xml "$work/java/"
  cp -R java/src/test "$work/java/src/"
  cd "$work"
  mojo build -t java,feign .
  mvn clean verify
)
```
