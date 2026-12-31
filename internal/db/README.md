# UDR database boundary

`UdrDbOperation` combines subscription, policy and application resource interfaces.
The processor owns HTTP responses and notifications. The MongoDB adapter owns
collection names, query filters, collation and patch application. No other
production package imports a database driver.

## Configuration and lifetime

Replace the old `configuration.dbConnectorType` and `configuration.mongodb`
settings with this block in the deployment's existing UDR configuration:

```yaml
configuration:
  db:
    type: mongodb
    mongodb:
      name: free5gc
      url: mongodb://127.0.0.1:27017
```

Other UDR settings are unchanged. Old settings remain supported with a startup
warning. An explicit `db` block takes precedence; an invalid block is an error,
not a reason to fall back. This repository does not contain a deployment config;
updating the main free5GC repository's config belongs to integration.

`Configuration.GetDbConfig` resolves and validates the selected configuration.
`dbfactory.NewUdrDb` selects the implementation. `mongodb.NewUdr` opens the
connection before the context and processor are created. Initialization failures
close it; `Start` closes it after shutdown, or if NRF registration fails.
`Close` disconnects the client and clears the legacy connection reference.

Phase one still uses the existing process-wide MongoDB client internally. Only
one database configuration can be active per process. The subscription JSON
Patch path uses the request context. Legacy mongoapi calls use their own contexts.

Reads follow client cancellation. Write handlers have a 30-second budget,
shortened to at most five more seconds on disconnect. This allows a pending
commit and notification readback to finish while bounding PostgreSQL pool use.
A late commit acknowledgement, a read failure or process termination can still
prevent notification. Callbacks are best effort. Shutdown allows five seconds
for HTTP handlers and two seconds for database close.

## Compatibility decisions

- `Document` keeps the existing JSON-to-map conversion and unknown response
  fields. All Put payloads and MergePatch payloads remain maps in this phase,
  including operator-specific maps; typed Patch items and query structs are used
  where the existing code already has them. `util.ToDocument` is the existing
  converter renamed to remove the BSON dependency.
- Get methods use `ErrNotFound`. Processor `dbResult` restores the existing
  `DATA_NOT_FOUND`/system-failure HTTP mapping. Influence PUT/DELETE explicitly
  accept a missing original record. `logDeleteError` preserves legacy delete
  handlers that log storage errors but still return success.
- Put retains existing fields. SMF registration, PFD, BDT, InfluenceData and UE
  policy set additionally return `existed` for existing status/notification logic.
  The PFD processor sets applicationId from the URI before writing and uses the
  same identifier in the response and creation Location.
- `GetUeSmPolicyData` is case-sensitive, while
  `GetUeSmPolicyDataIgnoreCase`, `ListSmfRegistrations` and `ListSmData` preserve
  their existing ignore-case behavior. DNN key escaping reuses `util.EscapeDnn`.
- Usage monitoring resource operations use `usageMonId`, but merge patches use
  `limitId`. Notification reads after a merge patch also use `limitId` to retrieve
  the updated record.
- `ListInfluenceData` preserves the AND combination of filters, AnyUE matching,
  internal-group precedence over SUPI and dotted S-NSSAI matching. An omitted
  query returns an empty array. A supplied empty S-NSSAI query remains distinct.
- Subscription JSON Patch rejects changes to ueId before persistence and
  stores top-level removals. Usage monitoring PATCH protects the limit ID.
  MongoDB conditionally replaces the original snapshot, with up to three
  attempts if another writer changed it. The policy operator-specific PATCH applies to
  the nested resource in the processor and stores the result through PUT.
- In-memory subscriptions remain in memory; the obsolete, unused collection
  parameter on SDM subscription creation is removed.

The MongoDB `subscription_data.go`, `policy_data.go` and `application_data.go`
implement the corresponding resource operations. `query.go` holds compound
queries and special patch behavior; `collections.go` holds the original names.
The old `internal/database` wrapper is removed. Handler and processor files keep
their existing resource responsibilities and now call these operations.

## Tests

Most API sanity tests inject generated GoMock instances. The notification test
runs once per configured backend (MONGODB_URL and POSTGRESQL_DSN), using a
temporary database or schema. Existing assertions cover SM policy key
normalization and the InfluenceData create/update/delete sequence. Configuration
tests cover both formats, precedence and invalid settings. The subscription race
test only adjusts the removed unused argument.

`dbtest.RunUdrSuite` exercises the resource methods through the interface. The
MongoDB runner seeds a fresh UUID-named database, runs the suite, then drops only
that database and closes the connection. Read-only resources need implementation
fixture setup because the UDR interface intentionally has no provisioning writes.
The fixture contract is documented above `RunUdrSuite`.

Commands for the person performing validation:

```sh
GOMAXPROCS=2 go test -p 1 ./...
MONGODB_URL=mongodb://127.0.0.1:27017 GOMAXPROCS=2 go test -p 1 ./internal/db/mongodb
```

Without `MONGODB_URL`, the MongoDB suite skips. The GitHub Actions test job supplies
that variable using its existing MongoDB service. Full network regression and DB
export comparison remain integration checks; unit tests alone do not prove API
and persisted-data equivalence across the whole deployment.

Mocks follow the repository's existing `github.com/golang/mock` convention and
version rather than adding a second mock framework. Regenerate with mockgen
v1.4.4 via `go generate ./internal/db`. CI checks for a generated-file diff.
The depguard rule prevents production imports from bypassing this boundary.

## PostgreSQL backend

PostgreSQL implements the same `UdrDbOperation` without changing processors or
requiring the MongoDB driver rewrite. Use PostgreSQL 16 or newer with ICU support
and pgx v5. Configure an existing database:

```yaml
configuration:
  db:
    type: postgresql
    postgresql:
      dsn: postgres://udr:password@127.0.0.1:5432/free5gc?sslmode=verify-full
      schema: udr
```

`schema` defaults to `udr`. The DSN also accepts pgx pool settings such as
`pool_max_conns` and `connect_timeout`. Use the appropriate TLS settings for the
deployment. A malformed DSN is reported without echoing credentials.

Manually apply `postgresql/migrations/001_init.sql` once to a dedicated empty schema before
starting UDR. For example, using an administrative DSN in `POSTGRESQL_DSN`:

```sh
psql "$POSTGRESQL_DSN" -v ON_ERROR_STOP=1 -c 'CREATE SCHEMA udr AUTHORIZATION udr'
PGOPTIONS='-c role=udr -c search_path=udr' psql "$POSTGRESQL_DSN" -v ON_ERROR_STOP=1 \
  -f internal/db/postgresql/migrations/001_init.sql
```

Here the administrative connection must either use the `udr` role when applying
the migration or grant that role access to the created tables and identity
sequences afterward. The application needs schema usage, table select/insert/
update/delete, and sequence usage, but does not need schema creation privileges.
The adapter checks the schema version at startup; it never creates or migrates
production tables automatically. Future schema updates use additional numbered
migrations. The version row tracks compatibility, not the migration number.
Only incompatible changes require a new version. This build accepts version 1.
The SQL runs in a transaction, so a failed migration leaves no partial
schema objects.

Each of the 30 legacy collections has its own table (see `postgresql/tables.go`).
The `doc` JSONB column preserves application fields. A separate identity primary
key supports multiple provisioned SM documents per UE/PLMN and preserves legacy
payloads that omit lookup fields. Generated lookup columns always follow `doc`;
B-tree indexes cover resource keys and S-NSSAI, and a GIN index covers DNN keys.
Unique indexes protect the exact lookup keys of 28 tables, including both
(ue_id, usage_mon_id) and (ue_id, limit_id) for usage monitoring. Provisioned
SM data supports multiple slices per UE/PLMN. The identity query searches by
SUPI or GPSI. Both retain non-unique indexes. Secondary filter and ignore-case
indexes are also non-unique. Resolve duplicate keys before importing data.
An earlier draft of 001 without these constraints requires a manual schema
update or a fresh schema before use.

Exact string lookups use the C collation. Existing ignore-case lookups use an
English ICU level-2 collation, including the serving PLMN and S-NSSAI SD in SM
queries; DNN object keys remain case sensitive. JSON numbers remain numeric for
PDU session/S-NSSAI matching. PostgreSQL and MongoDB ICU versions can differ;
non-ASCII collation edge cases need deployment-specific verification.

`postgresql/client.go` owns pool creation, schema checks, closing and error
translation. `store.go` provides parameterized single/multiple-row reads, PUT,
DELETE and transactional patch updates. Table/predicate strings originate only
inside the adapter; resource values are bound parameters. The three resource
files and `query.go` map domain methods to those operations. `patch.go` reuses the
same JSON patch library as mongoapi, retaining the compatibility decisions above.
The adapter uses READ COMMITTED. Startup retries transient network failures
and PostgreSQL startup (57P03) before NRF registration. Authentication errors,
missing migrations and incompatible versions fail startup.

PUT uses a transaction-scoped advisory lock for its lookup key, then a row lock
when updating. This prevents two adapter calls from concurrently inserting the
same previously absent resource and preserves the `existed` result. Patch updates
inside the adapter lock their original row and roll back on failure. Policy
operator-specific PATCH uses separate GET and PUT operations, so concurrent
changes to the map may overwrite one another. Different lookup keys can
proceed concurrently. External provisioning tools must coordinate writes and
respect resource identities; the advisory lock only coordinates this adapter.
Every database operation passes its context to pgx. Pool close drains borrowed
connections using pgxpool's close behavior.

The PostgreSQL test runner creates a UUID-named schema, applies the migration,
seeds the same fixture contract as MongoDB and runs `dbtest.RunUdrSuite`. Cleanup
only drops that schema. Additional tests cover concurrent PUT, failed-write
rollback, omitted payload keys, bound SQL values, context cancellation and schema
version rejection. To execute all tests against both backends:

```sh
POSTGRESQL_DSN='postgres://udr:password@127.0.0.1:5432/udr_test?sslmode=disable' \
MONGODB_URL=mongodb://127.0.0.1:27017 GOMAXPROCS=2 go test -p 1 ./...
```

The test role needs schema creation privileges. Without `POSTGRESQL_DSN`, only
PostgreSQL tests that need a server skip. CI supplies both database services and
runs both implementations through the same suite. Depguard restricts pgx imports
to the PostgreSQL adapter, with the existing test exception.

Changing the backend selects a different store; it does not copy MongoDB data.
Provisioning through webconsole and the other NFs still needs PostgreSQL support
or a coordinated migration before a complete free5GC deployment can switch.
This change adds no data migration, benchmark claim or full network regression.
