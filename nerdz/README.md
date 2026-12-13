NERDZ-API - Back-end
====================

In this folder you can find the NERDZ back-end implementation.

# Back-end types architecture

In the implementation of the NERDZ's type hierarchy, a lot of data structure are generated in order to manipulate all the
information that the social network manages. All the data structure are filled by a database ORM that is used
to avoid to rely on the specific query dialect when creating each query. In order to work with it, a specific type has been defined in the file
`types.go` which contains specific details that grant to the ORM to manage all the database's logic.

All the information it's not simply generated and consumed inside the system. In making available an API, we need to decouple all the internal data structure
from the one that are returned to the user by the system. It's absolutely **NOT** correct to return all the data exactly has they are stored in the database. For this reason,
according to the state-of-the-art pattern of the [Transfer Object](http://www.oracle.com/technetwork/java/transferobject-139757.html), we have defined a main structure
and a specific *transfer object type* which can be generated from it.

In particular, each type defined in the file `types.go` implements a specific interface, called `Transferable`, which let to it to define how will be generated
the companion transfer object type defined in the file `api_types.go`. Each transfer object type associated to the main struct, doesn't have all the ORM details
and is completely seperated from the database's logic.

Working in this way, will be necessary, to get each transfer object specific type for a data structure, to work a little with type conversion and type switch.
In a first moment this could be really tedious, but this approach has a lot of benefits that are appreciable only in the long-run.

# Back-end tests

The tests need a PostgreSQL server and a checkout of [nerdz.eu](https://github.com/nerdzeu/nerdz.eu)
(the API reads its languages and templates). `ci/testdb.sh` creates the test database: the current
NERDZ schema (from [nerdzeu/docker](https://github.com/nerdzeu/docker)), the migrations of this
repository and the data of [nerdz-test-db](https://github.com/nerdzeu/nerdz-test-db). It writes the
configuration file the tests read. `ci/test.sh` runs the tests, each package on a fresh copy of that
database, since the tests change the data. From the root of the repository:

```sh
docker run -d --name nerdz-api-test -e POSTGRES_PASSWORD=postgres -p 127.0.0.1:5432:5432 postgres:13.2
git clone --depth 1 --recurse-submodules https://github.com/nerdzeu/nerdz.eu _nerdz.eu
ci/testdb.sh _nerdz.eu > /tmp/nerdz-api-test.json
CONF_FILE=/tmp/nerdz-api-test.json ci/test.sh
```

`PGHOST`, `PGPORT`, `PGUSER` and `PGPASSWORD` select another server. To see the queries, set
`EnableLog` to `true` in the configuration and pass `-v` (`ci/test.sh -v`). The CI runs the same
scripts.
