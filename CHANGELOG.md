# Changelog

All notable changes to the Apify Go client are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.18.0] - 2026-12-18

### Added

- `Actor.IsListed`, `ListedAt`, and `DelistedAt`, the Store listing state of an Actor.

### Changed

- `APISpecVersion` is `v2-2026-12-18T135643Z`. The spec changes since `v2-2026-12-17T150442Z` only reword descriptions and add `GET /users/me/identity`, which the client does not model.
- `isListed`, `listedAt`, and `delistedAt` are no longer in the `Extra` map of `Actor`.

## [0.17.1] - 2026-12-11

### Changed

- `APISpecVersion` is `v2-2026-12-11T143942Z`. The spec changes since `v2-2026-12-02T102104Z` only
  restrict the 401 error types and update descriptions, which the client does not model.

## [0.17.0] - 2026-12-03

### Added

- `StoreCollectionClient.Search`, with `StoreSearchOptions` and `StoreSearchResult`, for a text
  search of Store Actors. The API answers it with one page of at most 100 Actors by relevance, and
  `Search` sends one request, requires a non-empty `StoreSearchOptions.Search`, and returns the
  Actors and the limit.
- `KeyValueStoreClient.SetRecordStream` and `SetRecordStreamWithEncoding`, `ActorClient.StartStream`
  and `CallStream`, and `TaskClient.StartStream` and `CallStream`, which send an `io.Reader` as the
  record value or the run input, so a large body is not held in memory. The stream is sent once,
  without compression or retries, and a redirect is an error. A task input stream holds a JSON
  object.
- `ActorStoreListItem.Categories`, `Stats` (the new `StoreActorStats`) and `IsVerified`.
- `TaskStartOptions.Log`, for the log redirection of `TaskClient.Call` and `CallStream`.
- `StreamedLogOptions.Since` and `StreamedLog.LastRedirectedAt`. A log stream that is cut off while
  the run goes on is reopened, and the redirection resumes after the last redirected message.

### Changed

- `StoreCollectionClient.List` and `Iterate` go through Apify Store in Store order. Paging through a
  search repeated the same Actors without end, as the API ignores the offset for it, so a search
  now goes through `StoreCollectionClient.Search`.
- `TaskClient.Call` now redirects the log of the run to `os.Stderr` while it waits, as
  `ActorClient.Call` does. Set `TaskStartOptions.Log.Disabled` to turn it off.
- An `io.Reader` as `ActorServerRequestOptions.Body` is sent as a stream. Before, it was serialized
  as JSON.
- `categories`, `stats` and `isVerified` of a Store Actor are no longer in
  `ActorStoreListItem.Extra`.
- `ActorVersionCollectionClient.Create` and `ActorVersionClient.Update` use the long timeout tier,
  since a version can carry its source files.
- Updated the documentation of `StoreListOptions` to the OpenAPI specification: the comma-separated
  `Category` IDs, and `IncludeUnrunnableActors` and `ResponseFormat`.
- Documented that the signature of `DatasetClient.CreateItemsPublicURL` and
  `KeyValueStoreClient.CreateKeysPublicURL` grants access to everything in the storage, and when
  `BuildClient.GetOpenAPIDefinition` needs a token.
- Added the `APIFY_AI` run origin to the `LastRunOptions.Origin` examples.
- `APISpecVersion` is `v2-2026-12-02T102104Z`.

### Deprecated

- `StreamedLogOptions.FromStart`. Use `Since`.

### Removed

- `StoreListOptions.Search` (use `StoreCollectionClient.Search`) and `SortBy`, which the API
  ignores.
- `StoreListOptions.AllowsAgenticUsers`, as the API no longer has the filter.

## [0.16.2] - 2026-11-24

### Security

- Raised the Go toolchain of `go.mod` and of the CI and publish workflows to 1.26.11, which fixes
  CVE-2026-97040 (GO-2026-6851). Build programs that use this client with Go 1.26.11, 1.27.4 or
  newer.

## [0.16.1] - 2026-11-20

### Added

- An integration test of `RunClient.Metamorph`, which runs the metamorph with the run's own token.
- A unit test that parses the reduced proxy view of a user, which the users endpoints can return.

### Changed

- Updated the documentation and code comments to the Server Actors wording and links of the
  OpenAPI specification: the Server Actor links in `docs/server_actors.md`, the
  `RunChargeOptions.RequestID` note on single-tenant runs, and the token used by
  `RunClient.Charge`.
- Documented that `UserClient.Get` returns only a reduced proxy view of the user, with `ID` and
  `Username` empty, when the request uses an Apify Proxy password.
- Documented that `RunClient.Metamorph` and `RunClient.MetamorphRaw` need the run's own API token.
- Updated the README to tell users to create the API token on the Integrations page, and that
  Apify Console shows it only once.
- Bumped `APISpecVersion` to `v2-2026-11-18T151559Z` and `ClientVersion` to `0.16.1`.

## [0.16.0] - 2026-11-10

### Added

- `RequestCompressionZstd` for `WithRequestCompression` and `ActorServerRequestOptions.Compression`.
- `ActorServerRequestOptions.ParentRequestID`, sent as the `X-Actor-Request-ID` header, so that a
  Server Actor calling another one passes its caller's pricing tier on.
- `zstd` in the documented `Content-Encoding` values of `SetRecordRawWithEncoding`.
- `RequestQueueClient.BatchAddRequestsWithOptions` and `BatchAddRequestsOptions`.
- `RequestQueueOperationInfo.UniqueKey`, set by batch add results.

### Changed

- `BatchAddRequests` retries the requests that the API did not process, up to 3 times by default,
  and sends up to 5 batches at once. A batch that fails with an API or transport error leaves its
  requests that were not added in `UnprocessedRequests`, and it is not an error of the call. An
  undecodable response or an ended context is still an error.
- Shortened and corrected the documentation and code comments.
- Bumped `APISpecVersion` to `v2-2026-11-09T143926Z` and `ClientVersion` to `0.16.0`.

## [0.15.0] - 2026-11-06

### Added

- `ActorClient.Server()` returns an `ActorServerClient` for Server Actors (formerly Actor Standby):
  `GetURL`, `GetOpenAPISpec`, `Request` and `RequestStream`. `ActorClient.Standby()` is a
  deprecated alias.
- `ErrNotServerActor`, and `FollowsRedirects`: the requests to a Server Actor do not follow
  redirects with the default `HTTPBackend`, so the token never reaches another host. A custom
  `HTTPBackend` that follows redirects has to check `FollowsRedirects` itself.
- `Actor.StandbyURL` (normalized) and `ActorVersion.ActorPath`, the Actor's directory inside the
  uploaded source of a `SOURCE_FILES` or `TARBALL` version.

### Changed

- `DatasetClient.CreateItemsPublicURL`, `CreateItemsPublicURLWithFormat` and
  `KeyValueStoreClient.CreateKeysPublicURL` reject an `expiresInSecs` of zero or below, which gave
  a URL that was already expired. Pass nil for a URL that never expires.
- Bumped `APISpecVersion` to `v2-2026-11-04T151257Z` and `ClientVersion` to `0.15.0`.
- `PaginationList.Count` of a page from `DatasetClient.ListItems` is the number of rows the API
  scanned, or the number of items returned when that is larger. With filters it can be above
  `len(Items)`. Iterators step by `Count`, capped at the requested limit.
- `standbyUrl` is no longer in the `Extra` map of `Actor`, and `actorPath` is no longer in the
  `Extra` map of `ActorVersion`.
- Documented that `TARBALL` is a zip archive, and the `actorPath` rules.

## [0.14.0] - 2026-10-30

### Added

- `RunListOptions.Deployment` and `StoreListOptions.IncludeInputSchema` list parameters.
- `UserClient` limits and monthly usage methods work on `client.User(id)` too, not only `Me()`.
- `StreamedLog` (`RunClient.NewStreamedLog`) redirects a run's log to a writer; `ActorClient.Call`
  and `CallRaw` use it by default, `ActorStartOptions.Log` configures or disables it.
- `RunClient.IterateDatasetItems` and `IterateRunDatasetItems[T]` iterate a run's dataset while it
  is still being filled.
- `KeyValueStoreClient.SetRecordRawWithOptions` and `SetRecordJSONWithOptions`.
- `RequestQueueClient.PaginateRequestsWithOptions` iterates with `Limit`, `Cursor` and `Filter`.
- Typed URL fields on the models (`ConsoleURL`, `ItemsPublicURL`, `RecordPublicURL`,
  `User.Profile`, `WebhookDispatch.Webhook` and others), returned normalized.

### Changed

- Bumped `APISpecVersion` to `v2-2026-10-29T100357Z` and `ClientVersion` to `0.14.0`.
- **Breaking:** `ActorVersionCollectionClient.List` and `Iterate` take no options.
- The typed URL fields are no longer in the `Extra` map of their model.
- `ListRequestsOptions.ExclusiveStartID` is deprecated in favor of `Cursor`.
- `RunClient.GetStreamedLog` is deprecated: it returns the raw stream, use `NewStreamedLog`.
- `Call` starts the run without a client-side timeout.
- Requests that are not idempotent (`Start`, `Build`, `PushItems`) are not retried after a timeout.
- Some `KeyValueStoreClient` and `DatasetClient` methods use the "long" timeout tier.
- Storages, log and public URLs of a `LastRun` carry its `status` and `origin` filters.
- Documented that `GetRecord` and `SetRecordRaw` handle raw bytes.

### Fixed

- `DatasetClient.PushItems` rejects values that are not a JSON object or an array of objects.
- Methods that lacked an ID check now fail on an empty or dot-segment ID.

## [0.13.1] - 2026-10-26

### Changed

- Bumped `APISpecVersion` to `v2-2026-10-26T112451Z` and `ClientVersion` to `0.13.1`.
- Documented that `RunClient.Resurrect` accepts runs with status `SUCCEEDED`, `FAILED`,
  `ABORTED` or `TIMED-OUT`.

## [0.13.0] - 2026-10-21

### Added

- `RunChargeOptions.RequestID` sends `requestId` to `Charge`, for multi-tenant Server Actor runs.
- `UserClient.MonthlyUsageWithOptions` selects the billing period with the spec's `date` query
  parameter; `MonthlyUsage` is unchanged.

### Changed

- Bumped `APISpecVersion` to `v2-2026-10-20T121847Z` and `ClientVersion` to `0.13.0`.
- Documented the spec's request changes: a new Actor is always private, `versions` must hold at
  least one version, and `SOURCE_CODE` is not accepted as a version `sourceType` in requests.
- Removed the discontinued `FLAT_PRICE_PER_MONTH` value from the documented `PricingModel`
  store filter values.
- Documented the version definition fields (`Versions().Create`, `Version(n).Update`) and the
  schedule `notifications` request field.
- CI and publish workflows now build with Go 1.26.10 and golangci-lint v2.15.0, and `go.mod`
  declares `toolchain go1.26.10`, the Go release that distrusts the compromised intermediate CA
  certificates. The minimum supported Go version (`go 1.23`) is unchanged;
  rebuild programs that use this client with Go 1.26.10, 1.27.3 or newer.
- Behavior change: `ActorEnvVar.Value` is empty in every API response for a secret. Passing such a
  returned object to `Update` unchanged used to fail and now overwrites the secret with an empty
  value, so set `Value` first.

### Fixed

- `ActorEnvVar.Value` is now always sent, so an empty value no longer fails with "value is required".

## [0.12.0] - 2026-10-19

### Added

- `KeyValueStoreClient.SetRecordRawWithEncoding`: stores a record that is already compressed
  (`gzip`, `br`, `deflate`), sending it as-is under `Content-Encoding` instead of compressing it
  a second time. Matches the reference client's `setRecord({ contentEncoding })`.
- `LogClient.GetBuffer`/`GetBufferWithOptions`: fetch the entire log as raw bytes instead of a
  decoded string. Matches the reference client's `log.get({ buffer: true })`.
- `DatasetClient.DownloadItemsStream`: like `DownloadItems`, but returns a Readable stream of
  the export instead of buffering it all into memory. Matches the reference client's
  `downloadItems(format, { stream: true })`.
- `KeyValueStoreClient.GetRecordStream`/`GetRecordStreamWithOptions`: like `GetRecord`, but
  returns the value as a stream instead of buffering it into memory. Matches the reference
  client's `getRecord(key, { stream: true })`.

### Changed

- Bumped `ClientVersion` to `0.12.0`.

## [0.11.0] - 2026-10-12

### Added

- `ActorStartOptions.WaitForResources`/`TaskStartOptions.WaitForResources`: retry
  `Start`/`StartRaw`/`Call`/`CallRaw` every 10 seconds while the API rejects the start for lack
  of resources (`actor-memory-limit-exceeded` or `concurrent-runs-limit-exceeded`), until it
  succeeds or the given number of seconds elapses. `WaitForResourcesIndefinitely` retries with
  no time bound. Matches the reference client's `waitForResources` option.

### Fixed

- `RunClient.WaitForFinish`/`BuildClient.WaitForFinish` (and `ActorClient.Call`/`CallRaw`,
  `TaskClient.Call`, which poll through them) now give up with the API's 404 error after the
  run/build keeps returning one for 3 seconds, instead of polling it for the full wait budget
  (unbounded calls default to ~11.5 days). A successful poll resets the 3-second window. Matches
  the reference client's fix.
- Every offset-paginated `Iterate` (and `IterateDatasetItems`/`IterateItems`) no longer stops at
  the `Total` reported by its first page: it now keeps requesting pages until one scans no rows,
  or the caller's `Limit` is reached, so rows added to a growing collection while the loop runs
  are no longer skipped. Draining an iterator with no `Limit` set now always ends with one extra
  request that finds an empty page. Matches the reference client's fix.
- `ActorVersionCollectionClient.Iterate` now fetches the version collection once instead of
  paging it: the endpoint ignores `offset`/`limit` and always returns every version in one
  response, which the previous Total-based stopping condition happened to terminate correctly on
  but the fix above no longer does. `ActorEnvVarCollectionClient.Iterate` already fetched once
  and is unaffected.

### Changed

- Bumped `APISpecVersion` to `v2-2026-10-08T073338Z`.
- Bumped `ClientVersion` to `0.11.0`.
- Updated `README.md`'s documented `APISpecVersion` example to match.

## [0.10.0] - 2026-10-02

### Added

- `Build.ImageDigest`, matching the spec's newly-documented build field (also present on the
  reference JS client's `Build`).
- `ActorClient.StartRaw`/`CallRaw` and `RunClient.MetamorphRaw`: send a raw-bytes input (e.g. a
  ZIP archive, paired with `options.ContentType`) instead of a JSON-serializable value, matching
  the reference client's Actor input now accepting raw bytes in addition to an object or array.
- `DatasetClient.CreateItemsPublicURLWithFormat`, matching the reference client's new `format`
  option on `createItemsPublicUrl`: builds the shareable items URL for an export format other
  than the default `json`.
- `APIError.IsInvalidRequest`/`IsUnauthorized`/`IsForbidden`/`IsNotFound`/`IsConflict`/
  `IsRateLimited`/`IsServerError`: status-classification predicates, the idiomatic equivalent of
  the reference client's `InvalidRequestError`/`UnauthorizedError`/.../`ServerError` subclasses
  (Go has no exception hierarchy to mirror them with).
- `ScheduleInvoked`, the typed entry of `ScheduleClient.GetLog`'s invocation log.
- `WithTimeoutShort`/`WithTimeoutMedium`/`WithTimeoutLong`/`WithTimeoutMax`: configurable
  per-operation default request timeouts (5s/30s/360s/360s), replacing a flat 360s timeout for
  every call. Every method is assigned the tier matching its expected duration (metadata
  reads/writes are `short`, listing/batch/trigger calls are `medium`, downloads/uploads/
  streaming are `long`); the polling behind `WaitForFinish`/`Call` runs with no client-imposed
  timeout, and a `waitForFinishSecs`/`WaitForFinish` parameter extends its tier to cover the
  requested server-side hold. `WithTimeout` is kept as an alias for `WithTimeoutMax`. Matches
  the reference client's timeout tiers; its parallel per-call `timeoutSecs`/`signal` options are
  not ported, since every method here already takes a `context.Context`, which composes with a
  tier's timeout to the same effect.
- `WithRequestCompression`: choose the request-body compression codec (`RequestCompressionAuto`
  — the existing brotli-then-gzip default —, `RequestCompressionBrotli`, or
  `RequestCompressionGzip`). Matches the reference client's `compression` constructor option.

### Fixed

- `RequestQueueClient.BatchAddRequests` now measures the whole input before sending anything,
  splitting into batches that respect both the API's 25-request limit and its (effective, after
  a small safety margin) 9 MiB payload-size limit — matching the public `@apify/consts`
  `MAX_PAYLOAD_SIZE_BYTES`. Previously it only chunked by count, so a batch of up to 25 large
  requests could exceed the server's payload limit as a single oversized request. A request too
  large for a batch of its own now fails the whole call before any batch is sent (naming the
  request's index), instead of after every batch before it has already gone out. Matches the
  reference client's `splitIntoJsonArrayBatches`, minus its automatic retry of a batch's
  `unprocessedRequests`.
- A caller-supplied resource ID, record key or request ID that is empty or a dot segment
  (`.`/`..`) is now rejected with an error instead of being embedded verbatim in the request
  path: a URL parser or intermediate proxy can resolve such a segment after this client has
  built the path, letting it escape to a different endpoint. Matches the reference client's
  `toPathSegment`.
- `get`/`delete` on a resource reached through a fixed sub-path with no ID of its own (e.g.
  `RunClient.Dataset()`, `RunClient.Log()`, `BuildClient.Log()`) now returns an error on a 404
  instead of silently resolving to "absent": the response cannot tell the run/build apart from
  the sub-resource as what is missing. A lookup by key or request ID (`GetRecord`, `GetRequest`,
  `RecordExists`) is unaffected, since there a 404 unambiguously means the record/request is
  missing. Matches the reference client's `catchNotFoundForResourceOrThrow`.
- `DatasetClient.GetStatistics`, `TaskClient.GetInput` and `ScheduleClient.GetLog` now return an
  error on a 404 instead of a `false`/empty "absent" result, since it always means the parent
  resource is gone. Their signatures drop the presence bool accordingly.
- `ScheduleClient.GetLog` now parses the invocation log into `[]ScheduleInvoked` (matching the
  endpoint's actual JSON response) instead of returning the raw response body as text.
- `get`/`delete` on a resource by its own ID now swallow a 404 of any `type`, matching the
  reference client's `NotFoundError`; previously only the `record-not-found`/
  `record-or-token-not-found` types were swallowed, so an unrelated 404 could pass as "not
  found" too.
- `Task.Description` is now `*string` (nullable/optional per the specification) instead of
  `string`, so a response omitting it is no longer indistinguishable from an explicit empty
  description.
- `WithBaseURL`/`WithPublicBaseURL` no longer double up the `/v2` version path when the given
  URL already ends in it (e.g. one read back from `ApifyClient.APIBaseURL`); matches the
  reference client's `toApiBaseUrl` fix.
- Request bodies are no longer compressed when their content type already carries its own
  compression (images, audio, video, common archive formats): compressing them again burned CPU
  for a result usually no smaller, sometimes larger. Mainly relevant to a raw-bytes Actor input
  sent via the new `StartRaw`/`CallRaw`/`MetamorphRaw`. Matches the reference client's
  `isCompressibleContentType`.
- `RunClient.Metamorph`/`MetamorphRaw` now send the target Actor ID in the `username~name` form
  (replacing `/` with `~`), matching every other Actor ID this client embeds in a request;
  previously a `username/name` target ID was sent percent-encoded verbatim as the
  `targetActorId` query parameter.
- `IterateDatasetItems`/`IterateItems` now advance and stop by the number of rows the API
  scanned (`X-Apify-Pagination-Count`) instead of the number of items a page returned: a `Clean`/
  `SkipEmpty`/`SkipHidden` filter could make the next page re-read rows the previous one already
  covered, `Unwind` could make it skip rows, and a page emptied entirely by a filter ended the
  iteration early even though rows remained. Every other collection's `Iterate` is unaffected,
  since the two numbers are the same there. Matches the reference client's fix.

### Changed

- Bumped `APISpecVersion` to `v2-2026-10-01T153946Z`.
- Bumped `ClientVersion` to `0.10.0`.
- Updated `README.md`'s documented `APISpecVersion` example to match.

## [0.9.2] - 2026-09-25

### Changed

- Synced against Apify OpenAPI spec `v2-2026-09-24T114302Z` (documentation-only spec change; no
  client behavior change).
- Documented that the `charge` idempotency-key header is required by the API and that the key
  expires 3 minutes after the charge.
- Documented the task-publish limits (10 published tasks per Actor, 100 per account; contact
  Apify support to raise either limit).
- Bumped `APISpecVersion` to `v2-2026-09-24T114302Z` and `ClientVersion` to `0.9.2`.
- Updated `README.md`'s documented `APISpecVersion` example to match.

## [0.9.1] - 2026-09-11

### Changed

- Synced against Apify OpenAPI spec `v2-2026-09-10T091137Z` (documentation-only spec change; no
  client code change).
- Bumped `APISpecVersion` to `v2-2026-09-10T091137Z` and `ClientVersion` to `0.9.1`.
- Updated `README.md`'s documented `APISpecVersion` example to match.

## [0.9.0] - 2026-09-04

### Added

- `Task.Description`, the human-readable summary shown on a task's public landing page
  (required, along with `Title`, to publish it).

### Changed

- Bumped `APISpecVersion` to `v2-2026-09-02T154542Z` and `ClientVersion` to `0.9.0`.
- Updated `README.md`'s documented `APISpecVersion` example to match.

## [0.8.3] - 2026-08-28

### Changed

- Bumped `APISpecVersion` to `v2-2026-08-27T071624Z` and `ClientVersion` to `0.8.3`.
- Updated `README.md`'s documented `APISpecVersion` example, which was stale by one spec
  version.

## [0.8.2] - 2026-08-15

### Changed

- Synced against Apify OpenAPI spec `v2-2026-08-14T072928Z`, which formally documents the
  Task `isPublic`/`publicConfig` fields this client already implemented; updated the
  `Task.IsPublic` doc comment and `docs/tasks.md` to no longer describe them as undocumented.
- Bumped `APISpecVersion` to `v2-2026-08-14T072928Z` and `ClientVersion` to `0.8.2`.
- Updated `README.md`'s documented `APISpecVersion` example, which was stale by two spec
  versions.

### Fixed

- Corrected the `TaskClient.Unpublish` doc comment (and the matching integration-test
  comment): the spec's `PUT /actor-tasks/{id}` description now states that both publishing
  and unpublishing require write permission to the task's Actor, which this client's comment
  had (incorrectly, per the previous release's changelog) claimed was not the case for
  unpublishing.

## [0.8.1] - 2026-08-11

### Changed

- Internal consistency cleanup: request methods that used raw HTTP-method string literals
  (`"PUT"`, `"DELETE"`, `"POST"`) now use the standard `net/http` method constants, matching
  the rest of the client. No public interface change.
- Replaced the non-idiomatic `http_MethodHead` constant with `http.MethodHead`.
- Extracted the repeated `"urlSigningSecretKey"` literal (used by the dataset and key-value-
  store public-URL builders) into a single named constant.
- Bumped `ClientVersion` to `0.8.1`.

### Fixed

- Corrected the `TaskClient.Unpublish` doc comment, which incorrectly claimed write permission
  to both the task and its Actor is required; verified against the live API that only write
  permission to the task itself is needed.

## [0.8.0] - 2026-08-10

### Added

- `TaskClient.Publish`/`Unpublish` methods (thin wrappers around `Update` that set
  `isPublic`), and `Task.IsPublic`/`PublicConfig` fields with the new `TaskPublicConfig` type,
  mirroring the reference JS client.

### Changed

- Synced against Apify OpenAPI spec `v2-2026-08-05T133145Z`.
- Bumped `APISpecVersion` to `v2-2026-08-05T133145Z` and `ClientVersion` to `0.8.0`.
- Removed the duplicated AI-disclaimer paragraph from `docs/README.md` and the package doc
  comment in `client.go`; it now appears only in the top-level `README.md`.

## [0.7.1] - 2026-07-14

### Changed

- Synced against Apify OpenAPI spec `v2-2026-07-13T092445Z`. The spec changes (added `402`
  and `408` error responses on the synchronous run and `resurrect` endpoints, and relaxed
  `required` on the run/build/key-value-store/webhook stats sub-schemas) need no code change:
  error responses are handled generically and stats sub-documents are not modelled as typed
  fields.
- Bumped `APISpecVersion` to `v2-2026-07-13T092445Z` and `ClientVersion` to `0.7.1`.

## [0.7.0] - 2026-07-12

### Changed

- **Breaking:** Merged the two client constructors into a single `NewClient(opts ...Option)`
  that takes functional options; the token is now supplied via `WithToken`. Removed
  `NewClientWithOptions` and the token-only `NewClient(token string)` signature.
- **Breaking:** Removed `KeyValueStoreClient.GetRecords` and `GetRecordsOptions`; the bulk
  records-download endpoint is not exposed by the reference JS client and is out of scope.
- **Breaking:** Removed `UserClient.MonthlyUsageForDate`; `MonthlyUsage` now matches the
  reference client's parameterless signature (current month only).
- Aligned the key-value-store keys iterator's cap-exhaustion check with the generic list
  iterator and clamped a negative page size to the server default in both.
- Bumped `ClientVersion` to `0.7.0`.

### Documentation

- Updated the README, `docs/` pages, and examples to construct the client with
  `apify.NewClient(apify.WithToken(...))`.
- Documented that `WithToken` is now optional: omitting it yields an unauthenticated client
  that can still call the few token-free endpoints (e.g. resolving a public Actor's default
  build). Added the `examples/public_build_no_token` example (and its `Test examples` smoke
  test) exercising the unauthenticated path end-to-end.
- Corrected the README Features list, which incorrectly claimed zero third-party dependencies;
  it now states the single `github.com/andybalholm/brotli` dependency used for Brotli
  request-body compression.

## [0.6.0] - 2026-07-10

### Added

- Lazy `Iterate` helpers on every list collection (`Actors`, `Runs`, `Builds`, `Tasks`,
  `Datasets`, `KeyValueStores`, `RequestQueues`, `Schedules`, `Webhooks`, `WebhookDispatches`,
  actor versions and env vars) plus dataset-item iteration (`DatasetClient.IterateItems` and the
  generic `IterateDatasetItems[T]`), backed by a new exported generic iterator type
  `ListIterator[T]`. As in the reference client's iterable `list()`, the options' `Limit` caps the
  total number of items yielded across all pages (unset means all), and the per-page size is a
  separate `chunkSize` argument (nil for the server default).
- Cursor-based key iteration on the key-value store: `KeyValueStoreClient.IterateKeys` returns a
  `KeyValueStoreKeysIterator` that lazily walks all keys via `nextExclusiveStartKey`, matching the
  reference client's iterable `listKeys()`. `Limit` caps the total keys yielded and `chunkSize` is
  the page size.

### Fixed

- The `Iterate` helpers now honor a caller-set `Offset` on the list options as the starting point
  (iteration begins there and the cap counts from that offset), instead of silently discarding it.
  Matches the reference client's `options.offset` handling.

### Changed

- Bumped `APISpecVersion` to `v2-2026-07-10T105921Z`.
- Bumped `ClientVersion` to `0.6.0`.
- **Breaking:** `StoreCollectionClient.Iterate` now takes a second `chunkSize *int64` argument and
  treats the options' `Limit` as a total-item cap rather than the per-page size, to match the
  reference client's iterator semantics. `StoreActorIterator` is now an alias of
  `ListIterator[ActorStoreListItem]`.
- Synced the `APISpecVersion` reference in the `README.md` "Versioning" section to match `version.go`.

### Documentation

- Documented how the client-side `Call`/`WaitForFinish` polling relates to `WithTimeout` (each
  poll asks the server to wait ≤60s, so the per-request timeout never cuts off a `nil` wait).
- Added a pointer to where API tokens come from (Apify Console → Settings → Integrations).
- Added the `IterateDatasetItems[T]` signature and a usage example to the storages guide.
- Added `WithPublicBaseURL` to the `NewClientWithOptions` sample and a note distinguishing
  `client.Build(id)` from `Actor.Build(...)`.

## [0.5.0] - 2026-07-09

### Changed

- **Breaking:** Renamed the exported version constants `CLIENT_VERSION` -> `ClientVersion` and
  `API_SPEC_VERSION` -> `APISpecVersion` to follow idiomatic Go naming (MixedCaps, not ALL_CAPS).
- Bumped `APISpecVersion` to `v2-2026-07-08T143931Z`.
- Bumped `ClientVersion` to `0.5.0`.

- Mapped the `User-Agent` OS token to match Node's `os.platform()` exactly: `windows` -> `win32`,
  `solaris`/`illumos` -> `sunos`, `ios` -> `darwin`; all other platforms are unchanged.

### Added

- Request bodies of 1024 bytes or larger are now compressed before being sent, preferring Brotli
  (`Content-Encoding: br`) and falling back to gzip (`Content-Encoding: gzip`).

## [0.4.7] - 2026-07-07

### Changed

- Bumped `API_SPEC_VERSION` to `v2-2026-07-07T132551Z`.
- Bumped `CLIENT_VERSION` to `0.4.7`.
- Synced the `API_SPEC_VERSION` reference in the `README.md` "Versioning" section to match `version.go`.

### Documentation

- Corrected the `LastRunOptions.Origin` doc comment: `origin` is now a documented query parameter of the
  `runs/last` endpoints in the OpenAPI spec (behavior unchanged; the client already sent it).

## [0.4.6] - 2026-07-07

### Changed

- Rewrote earlier `CHANGELOG.md` entries to satisfy the changelog requirements: condensed
  narrative prose into short change bullets and removed cross-client references to sibling
  implementations, references to requirement-tracking issues, and out-of-scope / not-implemented
  notes.
- Bumped `CLIENT_VERSION` to `0.4.6`.

## [0.4.5] - 2026-07-03

### Changed
- Bumped `API_SPEC_VERSION` to `v2-2026-07-02T131926Z`.
- Bumped `CLIENT_VERSION` to `0.4.5`.
- Synced the `API_SPEC_VERSION` reference in the `README.md` "Versioning" section to match `version.go`.

## [0.4.4] - 2026-07-01

### Changed
- Bumped `API_SPEC_VERSION` to `v2-2026-07-01T115402Z`.
- Bumped `CLIENT_VERSION` to `0.4.4`.
- Synced the `API_SPEC_VERSION` reference in the `README.md` "Versioning" section to match `version.go`.

## [0.4.3] - 2026-06-30

### Changed
- Bumped `API_SPEC_VERSION` to `v2-2026-06-30T091455Z`.
- Bumped `CLIENT_VERSION` to `0.4.3`.
- Synced the `API_SPEC_VERSION` reference in the `README.md` "Versioning" section to match `version.go`.

### Documentation
- `docs/actors.md`: document the nil-`waitSecs` behaviour of `Call`.

## [0.4.2] - 2026-06-29

### Changed
- Bumped `API_SPEC_VERSION` to `v2-2026-06-29T142258Z` (no in-scope API surface change).
- Bumped `CLIENT_VERSION` to `0.4.2`.
- Synced the `API_SPEC_VERSION` reference in the `README.md` "Versioning" section to match `version.go`.

## [0.4.1] - 2026-06-29

### Changed
- Documentation now states the client is **official, but experimental** and AI-generated/AI-maintained (`README.md`, `docs/README.md`, and the package-level doc comment in `client.go`).
- `README.md` "Releasing" section now documents that Go's publishing process has no central registry and therefore no "Trusted Publisher" mechanism — releases are cut by pushing a git tag read by the public Go module proxy, authenticated only by the built-in `GITHUB_TOKEN`.
- Documentation completeness pass (no API change): added a field table for `*APIError` and documented `AsAPIError` in `README.md`; added a `RunChargeOptions` field table in `docs/runs.md`; enumerated the webhook `Create` input keys in `docs/webhooks.md`; documented the request-queue locking method signatures in `docs/storages.md`.

### Fixed
- Corrected a stale `API_SPEC_VERSION` reference in the `README.md` "Versioning" section (`v2-2026-06-24T105326Z` → `v2-2026-06-25T142310Z`).
- `docs/storages.md`: `DownloadItems` now lists `JSONL` in its format list.
- Bumped `CLIENT_VERSION` to `0.4.1`.

## [0.4.0] - 2026-06-26

### Added

- `ActorClient.LastRunWithOptions` and `TaskClient.LastRunWithOptions` accept a `LastRunOptions` with `Status` and `Origin` filters, matching the reference client's `lastRun({ status, origin })`. The existing `LastRun(status string)` accessors delegate to the new methods (additive, non-breaking).

### Changed

- Bumped `API_SPEC_VERSION` to `v2-2026-06-25T142310Z`.
- Bumped `CLIENT_VERSION` to `0.4.0` (minor; additive `LastRunWithOptions` API).

### Fixed

- Cleaned up stale in-code comments around the `isAtHome` User-Agent flag that quoted the older, capitalized requirement wording (no behaviour change).

## [0.3.0] - 2026-06-25

### Fixed

- `ListRequestsOptions.Filter` (for `GET /v2/request-queues/{queueId}/requests`) is now `[]string` serialized comma-joined, matching the spec (an array of the enum values `locked`/`pending`, `style=form` `explode=false`). Breaking change to that field's type. The allowed values are exported as the `RequestFilterLocked` / `RequestFilterPending` constants.
- The `User-Agent` `isAtHome` flag is now based solely on the `APIFY_IS_AT_HOME` environment variable.

### Changed

- Bumped `API_SPEC_VERSION` to `v2-2026-06-24T105326Z`.
- Bumped `CLIENT_VERSION` to `0.3.0` (minor; breaking `Filter` type change).

## [0.2.3] - 2026-06-23

### Changed

- Bumped `API_SPEC_VERSION` to `v2-2026-06-23T113219Z`.
- Bumped `CLIENT_VERSION` to `0.2.3`.

## [0.2.2] - 2026-06-22

### Added

- CI: a manually triggered (`workflow_dispatch`) `Publish Go client` workflow (`.github/workflows/go-publish.yml`) that releases the module. Go is distributed by pushing a semver git tag, so the workflow runs the same gofmt/vet/lint/build/unit-test quality gate as CI, derives the tag from the `CLIENT_VERSION` constant in `version.go`, refuses to proceed if that tag already exists, then creates and pushes the `vX.Y.Z` tag, opens a GitHub release, and pings the public Go module proxy. It uses only the built-in `GITHUB_TOKEN` repository secret and supports a `dry_run` input.

### Changed

- Bumped `CLIENT_VERSION` to `0.2.2`.
- Documentation: added a "Releasing" subsection to the README "Versioning" section describing the tag-based Go distribution mechanism and the publish workflow.
- Documentation: added the "experimental, AI-generated and AI-maintained" disclaimer to `README.md` and `docs/README.md`, and softened the "official" wording accordingly.

## [0.2.1] - 2026-06-19

### Added

- CI: a standalone `Test examples` step in the Go integration workflow that runs the documentation example code end-to-end (the `TestExample*` smoke tests, each running `go run ./examples/<name>`) and validates that every in-documentation `go` snippet is valid, runnable, and gofmt-formatted (the new `TestDocSnippets*` tests). The `Integration tests` step now skips these so the two concerns stay separate.
- Tests: `tests/docs_snippets_test.go`, an offline doc-snippet harness that enforces that each in-documentation code snippet is valid, runnable, and properly formatted.

### Changed

- Workflow now also triggers on `docs/**` and `README.md` changes.

### Fixed

- Reformatted all `docs/` and README code snippets to canonical gofmt output and made the custom-HTTP-transport snippet a complete, compilable program.
- Corrected the README versioning note (`v2-2026-06-16T064758Z` → `v2-2026-06-18T095846Z`).

### Documentation

- Documented the shared `ListOptions` type and the `apify.ListDatasetItems[T]` generic helper (with a runnable typed-decoding example) in `docs/README.md` / `docs/storages.md`.
- Added field listings for the response models (`ActorRun`, `Build`, `User`, `ActorStoreListItem`, `Actor`, `Task`, `Schedule`, `Webhook`, `WebhookDispatch`) across `docs/runs.md`, `docs/builds.md`, `docs/misc.md`, and their resource pages.
- Added field tables in `docs/storages.md` for the storage option/parameter structs (`DatasetListItemsOptions`, `DatasetDownloadOptions`, `ListKeysOptions`, `GetRecordOptions`, `GetRecordsOptions`, `ListRequestsOptions`, `RequestQueueRequest`) and the storage return types (`KeyValueStoreRecord`, `KeyValueStoreKeysPage`, `RequestQueueHead`, `RequestQueueOperationInfo`, `BatchAddResult`).
- Expanded the run/Actor/store input option structs (`ActorStartOptions`, `ActorBuildOptions`, `ActorListOptions`, `StoreListOptions`, `RunResurrectOptions`, `MetamorphOptions`, `LogOptions`) into full field/type/meaning tables, and stated the closed enum sets definitively (`RunListOptions.Status`, `ListRequestsOptions.Filter`, `DatasetListItemsOptions.View`, `StorageListOptions`, `StoreListOptions.PricingModel`/`ResponseFormat`, `ActorStartOptions.ForcePermissionLevel`, `ActorListOptions.SortBy`, the 8-value `ActorJobStatus`, the version `sourceType`/`format` enums, and the 12-value `WebhookEventType`).
- Documented the schedule `actions` payload shape with a runnable `RUN_ACTOR` action example in `docs/schedules.md`.

## [0.2.0] - 2026-06-19

### Added

- `ActorClient.ValidateInputForBuild(ctx, input, build)` exposes the optional `build` query parameter on `POST /v2/actors/{actorId}/validate-input`. `ValidateInput` delegates with an empty build.
- `UserClient.MonthlyUsageForDate(ctx, date)` exposes the optional `date` query parameter on `GET /v2/users/me/usage/monthly`. `MonthlyUsage` delegates with an empty date.

### Changed

- Bumped `API_SPEC_VERSION` to `v2-2026-06-18T095846Z`.

## [0.1.0] - 2026-06-18

Initial release of the official Go client for the Apify API, verified against OpenAPI
specification version `v2-2026-06-16T064758Z`.

### Added

- Resource-oriented `ApifyClient` mirroring the JavaScript reference client, with accessors for Actors, Actor versions and environment variables, builds, runs, datasets, key-value stores, request queues, tasks, schedules, webhooks, webhook dispatches, the Apify Store, users, and logs.
- Replaceable HTTP transport via the `HTTPBackend` interface (default `DefaultHTTPBackend`), configurable through `WithHTTPBackend`.
- Cross-cutting request behaviour applied to every call: bearer-token authentication, the mandated `User-Agent` header, exponential-backoff-with-jitter retries (429, 5xx and network errors), and a growing-but-capped per-attempt timeout.
- Convenience helpers matching the reference client: `Actor.Call`/`Task.Call`, `Build.WaitForFinish`/`Run.WaitForFinish`, `Actor.DefaultBuild`, `Actor.ValidateInput`, `Run.Metamorph`/`Reboot`/`Resurrect`/`Charge`, run-nested default storages (`Run.Dataset`/`KeyValueStore`/`RequestQueue`/`Log`), lazy `Store.Iterate` and `RequestQueue.PaginateRequests` iterators, dataset `DownloadItems`/`GetStatistics`/`CreateItemsPublicURL`, key-value-store `GetRecords` (ZIP), record and key-list public URLs with HMAC-SHA256 signing, the request-queue lock lifecycle, and `ApifyClient.SetStatusMessage`.
- Public version constants `CLIENT_VERSION` and `API_SPEC_VERSION`.
- Forward-compatible models that capture unmodelled API fields in an `Extra` map.
- Offline unit tests (mock HTTP backend) covering retries, error parsing, 404→absent mapping, the User-Agent format, base-URL resolution, and the storage-signature scheme.
- Integration test suite (one simple GET plus one CRUD flow per resource) and runnable, CI-tested documentation examples.
- A language-specific GitHub Actions workflow that runs gofmt, go vet, build, unit tests and integration tests, triggered by PRs to master touching Go code or manual dispatch. CI also runs `golangci-lint` (errcheck, govet, ineffassign, staticcheck, unused, misspell), configured in `.golangci.yml`.

### Fixed

- `RunClient.Charge` now always sends an `idempotency-key` header (auto-generated when not supplied), so a transport-retried charge is applied at most once — matching the reference client and preventing double-charging.
- `KeyValueStoreClient.GetRecord` now defaults `attachment` to the truthy form, matching the reference client's record-fetch behaviour (serialised on the wire as `attachment=1`).
- `WaitForFinish` (used by `Run.WaitForFinish`, `Build.WaitForFinish`, `Actor.Call`, `Task.Call`) no longer hangs forever on a transient `404` during an indefinite wait (`waitSecs == nil`); it polls through `404`s on a pure time bound and returns a descriptive error if the resource never becomes available within the budget.

### Changed

- `RunClient.Charge` now takes a `RunChargeOptions{EventName, Count, IdempotencyKey}` struct.
- `RunClient.Metamorph` now takes a `MetamorphOptions{Build, ContentType}` struct.
- `RunResurrectOptions` gained `MaxItems`, `MaxTotalChargeUsd`, `RestartOnError`.
- `RunClient.GetWithWait` and `BuildClient.GetWithWait` expose the spec's `waitForFinish` query parameter for a server-side synchronous fetch.
- `RunCollectionClient.List` `Status` filter accepts multiple statuses (`[]string`, comma-separated).
- `RequestQueueClient.BatchAddRequests` auto-chunks inputs at the API's 25-per-call limit and returns a typed `BatchAddResult{ProcessedRequests, UnprocessedRequests}`.
- `RequestQueueClient.ListRequests` validates its options (mutually-exclusive `ExclusiveStartID`/`Cursor`; `Filter` restricted to `locked`/`pending`).
- Tasks use a dedicated `TaskStartOptions` that omits the Actor-only `contentType` and `forcePermissionLevel` fields (which the task run endpoint does not accept).
- `LogClient` exposes the spec's `raw`/`download` options via `GetWithOptions`/`StreamWithOptions`, and `RunClient.GetStreamedLog` provides a raw live-stream convenience.
- `RunClient.Abort` now takes `gracefully *bool` instead of `bool` (`nil` omits the `gracefully` query parameter).
