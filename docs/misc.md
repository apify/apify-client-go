# Store, users, and logs

## Apify Store

Browse and search public Actors with `client.Store()`. The API serves the Store in two ways, and the client has a method for each: `List` and `Iterate` go through the whole Store in Store order, page by page, and `Search` returns the Actors that match a query best, as a single page.

| Method | Description |
| --- | --- |
| `List(ctx, StoreListOptions) (PaginationList[ActorStoreListItem], error)` | One page of Store Actors in Store order. |
| `Iterate(StoreListOptions, chunkSize *int64) *StoreActorIterator` | Lazy iterator over matching Actors in Store order. `Limit` caps the total yielded; `chunkSize` is the page size. |
| `Search(ctx, StoreSearchOptions) (StoreSearchResult, error)` | The Actors that match a text query best, best match first, as a single page of at most 100. |

`StoreListOptions` (all fields optional):

| Field | Type | Meaning |
|---|---|---|
| `Offset` | `*int64` | Number of Actors to skip. |
| `Limit` | `*int64` | Maximum number of Actors to return. The default and the maximum are 1000. |
| `Category` | `*string` | Filter Actors by category. Takes one or more category IDs, separated by commas and case-insensitive; an Actor must match all of them, for example `AI_AND_ML`. An unknown category makes the API answer with a 400 error. |
| `Username` | `*string` | Filter Actors by owner username. |
| `PricingModel` | `*string` | Filter by pricing model. Accepted values: `FREE`, `PRICE_PER_DATASET_ITEM`, `PAY_PER_EVENT`. |
| `IncludeUnrunnableActors` | `*bool` | Turn off the safety filter that leaves out Actors that are not safe to run automatically, such as those of developers without a verified identity and Actors with full permissions that have few users. |
| `ResponseFormat` | `*string` | Shape of the response. `full` (default) returns every field, and `agent` a reduced field set for LLM consumers, in which `URL`, `UserPictureURL`, `IsVerified` and the optional `Stats` counts are `nil`. |
| `IncludeInputSchema` | `*bool` | Add to each Actor an `inputSchema` field with a compact version of its default build's input schema. With it set, the API defaults `Limit` to 10 and does not accept a larger one. |

`StoreSearchOptions` has the same `Limit`, `Category`, `Username`, `PricingModel`, `IncludeUnrunnableActors`, `ResponseFormat` and `IncludeInputSchema` fields, with these differences: there is no `Offset`, as the API ignores it for a search, `Limit` defaults to 100 and is reduced to 100 if larger, and `Search` is added.

| Field | Type | Meaning |
|---|---|---|
| `Search` | `string` | Text to search for. Required: `Search` returns an error, without a request, if it is empty. |

`StoreSearchResult` has the fields `Items` (`[]ActorStoreListItem`, best match first) and `Limit` (`int64`, the number of Actors the API allowed in the result). The API sends no next page and does not report how many Actors match in total, so a result with `len(Items) == Limit` can be cut off: narrow it down with a more specific query or with `Category`, `Username` or `PricingModel`.

Each item is an `ActorStoreListItem`:

| Field | Type | Meaning |
|---|---|---|
| `ID` | `string` | Unique Actor ID. |
| `Name` | `string` | Technical name of the Actor. |
| `Username` | `string` | Username of the Actor's owner. |
| `Title` | `string` | Human-readable title (may be empty; fall back to `Name`). |
| `URL` | `*string` | URL of the Actor's page in the Apify Store, normalized. `nil` when there is none. |
| `UserPictureURL` | `*string` | URL of the owner's profile picture, normalized. `nil` when there is none. |
| `Categories` | `[]string` | IDs of the categories the Actor belongs to, for example `AI_AND_ML`. `nil` when the API reports none. |
| `Stats` | `StoreActorStats` | Usage statistics and Store metrics: `TotalUsers`, `ActorReviewRating` and `ActorReviewCount`, plus `TotalRuns`, `TotalUsers7Days`, `TotalUsers30Days` and `TotalUsers90Days` (`*int64`, `nil` when absent). |
| `IsVerified` | `*bool` | Whether the Actor's developer has a verified identity. `nil` when the API does not return it. |
| `Extra` | `map[string]json.RawMessage` | Any other fields returned by the API (forward compatibility). |

```go
// Limit caps the total number of Actors yielded; the second argument is the per-page size.
it := client.Store().Iterate(apify.StoreListOptions{Limit: apify.Ptr(int64(20)), Category: apify.Ptr("AI_AND_ML")}, apify.Ptr(int64(10)))
for {
	actor, err := it.Next(ctx)
	if err != nil {
		log.Fatal(err)
	}
	if actor == nil {
		break
	}
	fmt.Println(actor.Title, actor.ID)
}

// Find the Actors that match a query best.
result, err := client.Store().Search(ctx, apify.StoreSearchOptions{Search: "web scraper", Limit: apify.Ptr(int64(10))})
if err != nil {
	log.Fatal(err)
}
for _, actor := range result.Items {
	fmt.Println(actor.Title, actor.ID)
}
```

## Users

`client.Me()` returns a client for the current account; `client.User(id)` for another user.

| Method | Description |
| --- | --- |
| `Get(ctx) (User, bool, error)` | Account details (private for `Me()`, public otherwise). With an Apify Proxy password as the token, the API returns only a reduced proxy view: `ID` and `Username` are empty and its fields (`plan`, `effectivePlatformFeatures`, `isPaying`) are in `Extra`. |
| `MonthlyUsage(ctx) (json.RawMessage, error)` | Current month's usage. |
| `MonthlyUsageWithOptions(ctx, MonthlyUsageOptions) (json.RawMessage, error)` | Usage for the period containing `Date` (`YYYY-MM-DD`; empty means current). |
| `Limits(ctx) (json.RawMessage, error)` | The account's limits. |
| `UpdateLimits(ctx, newLimits any) error` | Update the account's limits. |

The `User` value returned by `Get` carries the account's public fields; for `Me()` the API
also returns private account details, which are preserved in `Extra`:

| Field | Type | Meaning |
|---|---|---|
| `ID` | `string` | Unique user ID. |
| `Username` | `string` | The user's username. |
| `Profile` | `*UserProfile` | The public profile: `Name`, `PictureURL` and `WebsiteURL` (both `*string`, normalized URLs), and an `Extra` map for the other fields. `nil` if the API does not return one. |
| `Extra` | `map[string]json.RawMessage` | Any other fields returned by the API (private details for `Me()`). |

The usage and limits methods work on `Me()` and on `User(id)` (by ID or username). The API serves them only for your own account or for the organization your API token belongs to, and rejects tokens with limited permissions.

`MonthlyUsage` reports usage for the current month and returns the raw JSON usage report from
the API — a JSON object with the account's usage breakdown and totals for the period.

```go
user, ok, err := client.Me().Get(ctx)
if err != nil {
	log.Fatal(err)
}
if !ok {
	log.Fatal("account not found")
}
fmt.Println(user.Username)

usage, err := client.Me().MonthlyUsage(ctx)
if err != nil {
	log.Fatal(err)
}
fmt.Println(string(usage)) // raw JSON usage report for the current month
```

## Logs

`client.Log(buildOrRunID)` accesses a build or run log (also via `client.Run(id).Log()` /
`client.Build(id).Log()`):

| Method | Description |
| --- | --- |
| `Get(ctx) (string, bool, error)` | The entire log as text. |
| `GetWithOptions(ctx, LogOptions) (string, bool, error)` | Read with options (`Raw`, `Download`). |
| `GetBuffer(ctx) ([]byte, bool, error)` | The entire log as raw bytes, e.g. for writing it straight to a file. |
| `GetBufferWithOptions(ctx, LogOptions) ([]byte, bool, error)` | Read as raw bytes with options (`Raw`, `Download`). |
| `Stream(ctx) (io.ReadCloser, error)` | A live stream of the log; close when done. |
| `StreamWithOptions(ctx, LogOptions) (io.ReadCloser, error)` | Stream with options (`Raw`, `Download`). |

`LogOptions` (all fields optional):

| Field | Type | Meaning |
|---|---|---|
| `Raw` | `*bool` | Return the unprocessed log content (no platform post-processing). |
| `Download` | `*bool` | Set `Content-Disposition` so the log is served as a download. |

`client.Run(id).GetStreamedLog(ctx)` is deprecated: despite the name it returns the raw live
stream, like `Log().StreamWithOptions` with `Raw` set. To redirect the log message by message to
a writer, with a prefix, use `NewStreamedLog`; see [log redirection](runs.md#log-redirection).

```go
// Read the whole log.
logText, ok, err := client.Run(runID).Log().Get(ctx)

// Or stream it live, as raw bytes.
stream, err := client.Run(runID).Log().Stream(ctx)
if err != nil {
	log.Fatal(err)
}
defer stream.Close()
_, _ = io.Copy(os.Stdout, stream)
```
