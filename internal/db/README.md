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
one database configuration can be active per process. Method contexts are passed
from HTTP requests, but the existing storage operations do not consume them yet.
No new ping, index, transaction, concurrency guarantee or patch correction is
introduced here.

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
  Callers retain their original document key fields, including the existing PFD
  payload behavior; the adapter does not add fields that were previously absent.
- `GetUeSmPolicyData` is case-sensitive, while
  `GetUeSmPolicyDataIgnoreCase`, `ListSmfRegistrations` and `ListSmData` preserve
  their existing ignore-case behavior. DNN key escaping reuses `util.EscapeDnn`.
- Usage monitoring resource operations use `usageMonId`, but merge patches use
  `limitId`. `GetUsageMonDataForUe` preserves the existing notification read by UE
  alone. These differences are intentional compatibility requirements.
- `ListInfluenceData` preserves the AND combination of filters, AnyUE matching,
  internal-group precedence over SUPI and dotted S-NSSAI matching. An omitted
  query returns an empty array. A supplied empty S-NSSAI query remains distinct.
- `getOne` centralizes missing-record translation. `patchOne` reuses the existing
  read/JSON-patch/read sequence. Patch remove/null behavior and the top-level
  writes of JSONPatchExtend are deliberately retained for a separate change.
- In-memory subscriptions remain in memory; the obsolete, unused collection
  parameter on SDM subscription creation is removed.

The MongoDB `subscription_data.go`, `policy_data.go` and `application_data.go`
implement the corresponding resource operations. `query.go` holds compound
queries and special patch behavior; `collections.go` holds the original names.
The old `internal/database` wrapper is removed. Handler and processor files keep
their existing resource responsibilities and now call these operations.

## Tests

API sanity tests inject generated GoMock instances; they no longer connect to or
clear MongoDB. Existing response assertions remain, including SM policy key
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
