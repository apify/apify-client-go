package apify

import (
	"encoding/json"
	"errors"
	"io"
	"time"
)

// Extra is the catch-all map of unmodelled JSON fields. Most resource models carry one so
// that unknown fields are preserved rather than dropped. Forward compatibility with additive
// API fields holds for every model regardless: the client never sets DisallowUnknownFields,
// so encoding/json silently ignores fields a model does not declare.
type Extra = map[string]json.RawMessage

// unmarshalWithExtra unmarshals data into the typed value v (which must be a pointer to a
// struct) and additionally collects any JSON keys not mapped to a struct field into extra.
//
// This gives every model forward compatibility with additive API fields without hand-writing
// an UnmarshalJSON for each one: the model's UnmarshalJSON delegates here.
func unmarshalWithExtra(data []byte, v any, known map[string]struct{}, extra *Extra) error {
	// First, unmarshal the typed fields. v must be an alias that does NOT re-enter this
	// model's UnmarshalJSON (callers pass a type alias to avoid infinite recursion).
	if err := json.Unmarshal(data, v); err != nil {
		return err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := Extra{}
	for k, val := range raw {
		if _, ok := known[k]; !ok {
			out[k] = val
		}
	}
	if len(out) > 0 {
		*extra = out
	}
	return nil
}

// Actor is an Actor on the Apify platform.
type Actor struct {
	// ID is the unique Actor ID.
	ID string `json:"id"`
	// UserID is the ID of the user who owns the Actor.
	UserID string `json:"userId"`
	// Name is the technical name of the Actor (used in API paths).
	Name string `json:"name"`
	// Username is the username of the Actor's owner.
	Username string `json:"username"`
	// Title is the human-readable title shown in the UI.
	Title string `json:"title"`
	// Description describes what the Actor does.
	Description string `json:"description"`
	// IsPublic reports whether the Actor is publicly available in Apify Store.
	IsPublic bool `json:"isPublic"`
	// CreatedAt is when the Actor was created.
	CreatedAt *time.Time `json:"createdAt"`
	// ModifiedAt is when the Actor was last modified.
	ModifiedAt *time.Time `json:"modifiedAt"`
	// StandbyURL is the URL of the Actor's server, normalized, which [ActorServerClient] sends
	// requests to. Nil when the Actor is not a Server Actor.
	StandbyURL *string `json:"standbyUrl,omitempty"`
	// IsListed reports whether the Actor is listed in Apify Store. Nil if the Actor was never
	// listed, the listing is pending, or the response does not carry it, as in the items of
	// [ActorCollectionClient.List] and [ActorCollectionClient.Iterate].
	IsListed *bool `json:"isListed,omitempty"`
	// ListedAt is when the Actor was last listed in Apify Store. Delisting the Actor does not
	// clear it. Nil when the Actor was never listed or the response does not carry it.
	ListedAt *time.Time `json:"listedAt,omitempty"`
	// DelistedAt is when the Actor was last delisted from Apify Store. Listing the Actor again
	// does not clear it. Nil when the Actor was never delisted or the response does not carry it.
	DelistedAt *time.Time `json:"delistedAt,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (a *Actor) UnmarshalJSON(data []byte) error {
	type alias Actor
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(a), known, &a.Extra); err != nil {
		return err
	}
	return normalizeOptionalURLField("standbyUrl", &a.StandbyURL)
}

// ActorRun is a single execution of an Actor.
type ActorRun struct {
	// ID is the unique run ID.
	ID string `json:"id"`
	// ActID is the ID of the Actor that produced this run.
	ActID string `json:"actId"`
	// ActorTaskID is the ID of the task that started this run, if any.
	ActorTaskID string `json:"actorTaskId"`
	// UserID is the ID of the user who owns the run.
	UserID string `json:"userId"`
	// Status is the current run status. One of the eight ActorJobStatus values: READY, RUNNING,
	// SUCCEEDED, FAILED, TIMING-OUT, TIMED-OUT, ABORTING, ABORTED.
	Status string `json:"status"`
	// StatusMessage is an optional human-readable status message.
	StatusMessage string `json:"statusMessage"`
	// StartedAt is when the run started.
	StartedAt *time.Time `json:"startedAt"`
	// FinishedAt is when the run finished (absent while still running).
	FinishedAt *time.Time `json:"finishedAt"`
	// BuildID is the ID of the build used for the run.
	BuildID string `json:"buildId"`
	// DefaultDatasetID is the ID of the run's default dataset.
	DefaultDatasetID string `json:"defaultDatasetId"`
	// DefaultKeyValueStoreID is the ID of the run's default key-value store.
	DefaultKeyValueStoreID string `json:"defaultKeyValueStoreId"`
	// DefaultRequestQueueID is the ID of the run's default request queue.
	DefaultRequestQueueID string `json:"defaultRequestQueueId"`
	// ContainerURL is the URL of the run's container (for live access), normalized.
	ContainerURL string `json:"containerUrl"`
	// ConsoleURL is the URL of the run in the Apify Console, normalized.
	ConsoleURL string `json:"consoleUrl"`
	// Output holds the output links of the run (name to URL), generated from the output schema
	// of the Actor build and normalized. Nil if the build defines no output schema.
	Output map[string]string `json:"output,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (r *ActorRun) UnmarshalJSON(data []byte) error {
	type alias ActorRun
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(r), known, &r.Extra); err != nil {
		return err
	}
	return errors.Join(
		normalizeURLField("containerUrl", &r.ContainerURL),
		normalizeURLField("consoleUrl", &r.ConsoleURL),
		normalizeURLMap("output", r.Output),
	)
}

// IsTerminal reports whether the run has reached a terminal (finished) status.
func (r *ActorRun) IsTerminal() bool {
	return isTerminalStatus(r.Status)
}

// Build is a single build of an Actor.
type Build struct {
	// ID is the unique build ID.
	ID string `json:"id"`
	// ActID is the ID of the Actor this build belongs to.
	ActID string `json:"actId"`
	// Status is the current build status.
	Status string `json:"status"`
	// StartedAt is when the build started.
	StartedAt *time.Time `json:"startedAt"`
	// FinishedAt is when the build finished (absent while still building).
	FinishedAt *time.Time `json:"finishedAt"`
	// BuildNumber is the human-readable build number (e.g. "0.1.2").
	BuildNumber string `json:"buildNumber"`
	// ImageDigest is the digest of the built Docker image manifest (without the "sha256:"
	// prefix); compare two builds' digests to see if their image contents differ. Nil if not
	// yet available (e.g. the build has not finished, or predates the API recording it).
	ImageDigest *string `json:"imageDigest,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (b *Build) UnmarshalJSON(data []byte) error {
	type alias Build
	known := knownJSONKeys(alias{})
	return unmarshalWithExtra(data, (*alias)(b), known, &b.Extra)
}

// IsTerminal reports whether the build has reached a terminal (finished) status.
func (b *Build) IsTerminal() bool {
	return isTerminalStatus(b.Status)
}

// Task is a pre-configured Actor run (an Actor task).
type Task struct {
	// ID is the unique task ID.
	ID string `json:"id"`
	// ActID is the ID of the Actor this task runs.
	ActID string `json:"actId"`
	// UserID is the ID of the user who owns the task.
	UserID string `json:"userId"`
	// Name is the technical name of the task.
	Name string `json:"name"`
	// Title is the human-readable title shown in the UI.
	Title string `json:"title"`
	// Description is the human-readable summary shown on the task's public landing page.
	// Required, along with Title, to publish the task. Nullable/optional per the OpenAPI
	// specification, so nil distinguishes "not set" from an empty string.
	Description *string `json:"description,omitempty"`
	// CreatedAt is when the task was created.
	CreatedAt *time.Time `json:"createdAt"`
	// ModifiedAt is when the task was last modified.
	ModifiedAt *time.Time `json:"modifiedAt"`
	// IsPublic reports whether the task is published on its public landing page, derived from
	// PublicConfig.PublishedAt; use TaskClient.Publish/Unpublish to change it. Kept as *bool
	// (the OpenAPI schema declares a plain boolean) so a missing field can be distinguished
	// from false.
	IsPublic *bool `json:"isPublic,omitempty"`
	// PublicConfig is the public-facing display configuration of the task's landing page, set
	// when the task has been configured for publishing (nil otherwise).
	PublicConfig *TaskPublicConfig `json:"publicConfig,omitempty"`
	// StandbyURL is the URL of the task's Server Actor endpoint, normalized. Nil when the task
	// has none.
	StandbyURL *string `json:"standbyUrl,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (t *Task) UnmarshalJSON(data []byte) error {
	type alias Task
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(t), known, &t.Extra); err != nil {
		return err
	}
	return normalizeOptionalURLField("standbyUrl", &t.StandbyURL)
}

// TaskPublicConfig is the public-facing display configuration of a task's public landing page.
//
// The task is published when PublishedAt is set and unpublished when it is nil. PublishedAt is
// read-only from the client's perspective; use TaskClient.Publish/Unpublish to change the
// publication state.
type TaskPublicConfig struct {
	// PublishedAt is when the task was published, or nil if it is not published.
	PublishedAt *time.Time `json:"publishedAt"`
	// SEOTitle is the title shown in search-engine results for the landing page.
	SEOTitle *string `json:"seoTitle,omitempty"`
	// SEODescription is the description shown in search-engine results for the landing page.
	SEODescription *string `json:"seoDescription,omitempty"`
	// Categorization is a free-form category label for the landing page.
	Categorization *string `json:"categorization,omitempty"`
	// InputSchemaFields lists the input schema field names highlighted on the landing page.
	InputSchemaFields []string `json:"inputSchemaFields,omitempty"`
	// DatasetName is the display name used for the task's default dataset on the landing page.
	DatasetName *string `json:"datasetName,omitempty"`
	// DatasetView is the name of the dataset view shown on the landing page.
	DatasetView *string `json:"datasetView,omitempty"`
}

// Dataset stores structured results from Actor runs.
type Dataset struct {
	// ID is the unique dataset ID.
	ID string `json:"id"`
	// Name is the dataset name (empty for unnamed datasets).
	Name string `json:"name"`
	// UserID is the ID of the user who owns the dataset.
	UserID string `json:"userId"`
	// CreatedAt is when the dataset was created.
	CreatedAt *time.Time `json:"createdAt"`
	// ModifiedAt is when the dataset was last modified.
	ModifiedAt *time.Time `json:"modifiedAt"`
	// ItemCount is the number of items currently stored.
	ItemCount int64 `json:"itemCount"`
	// ConsoleURL is the URL of the dataset in the Apify Console, normalized.
	ConsoleURL string `json:"consoleUrl"`
	// ItemsPublicURL is the public URL of the dataset's items, normalized. It carries a
	// signature for a private dataset.
	ItemsPublicURL string `json:"itemsPublicUrl"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (d *Dataset) UnmarshalJSON(data []byte) error {
	type alias Dataset
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(d), known, &d.Extra); err != nil {
		return err
	}
	return errors.Join(
		normalizeURLField("consoleUrl", &d.ConsoleURL),
		normalizeURLField("itemsPublicUrl", &d.ItemsPublicURL),
	)
}

// KeyValueStore stores arbitrary data records.
type KeyValueStore struct {
	// ID is the unique store ID.
	ID string `json:"id"`
	// Name is the store name (empty for unnamed stores).
	Name string `json:"name"`
	// UserID is the ID of the user who owns the store.
	UserID string `json:"userId"`
	// CreatedAt is when the store was created.
	CreatedAt *time.Time `json:"createdAt"`
	// ModifiedAt is when the store was last modified.
	ModifiedAt *time.Time `json:"modifiedAt"`
	// ConsoleURL is the URL of the store in the Apify Console, normalized.
	ConsoleURL string `json:"consoleUrl"`
	// KeysPublicURL is the public URL listing the store's keys, normalized. It carries a
	// signature for a private store.
	KeysPublicURL string `json:"keysPublicUrl"`
	// RecordsPublicURL is the public URL prefix of the store's records, normalized.
	RecordsPublicURL string `json:"recordsPublicUrl"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (k *KeyValueStore) UnmarshalJSON(data []byte) error {
	type alias KeyValueStore
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(k), known, &k.Extra); err != nil {
		return err
	}
	return errors.Join(
		normalizeURLField("consoleUrl", &k.ConsoleURL),
		normalizeURLField("keysPublicUrl", &k.KeysPublicURL),
		normalizeURLField("recordsPublicUrl", &k.RecordsPublicURL),
	)
}

// KeyValueStoreKey is a single key listed from a key-value store.
type KeyValueStoreKey struct {
	// Key is the record key.
	Key string `json:"key"`
	// Size is the record size in bytes.
	Size int64 `json:"size"`
	// RecordPublicURL is the public URL of the record, normalized. It carries a signature for a
	// private store.
	RecordPublicURL string `json:"recordPublicUrl"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (k *KeyValueStoreKey) UnmarshalJSON(data []byte) error {
	type alias KeyValueStoreKey
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(k), known, &k.Extra); err != nil {
		return err
	}
	return normalizeURLField("recordPublicUrl", &k.RecordPublicURL)
}

// KeyValueStoreKeysPage is a page of keys from a key-value store.
type KeyValueStoreKeysPage struct {
	// Limit is the maximum number of keys requested.
	Limit int64 `json:"limit"`
	// IsTruncated reports whether more keys are available.
	IsTruncated bool `json:"isTruncated"`
	// ExclusiveStartKey is the key the listing started after.
	ExclusiveStartKey string `json:"exclusiveStartKey"`
	// NextExclusiveStartKey is the key to pass to fetch the next page.
	NextExclusiveStartKey string `json:"nextExclusiveStartKey"`
	// Items are the listed keys.
	Items []KeyValueStoreKey `json:"items"`
}

// KeyValueStoreRecord is a single record retrieved from a key-value store. Its Value holds
// the raw bytes; callers can decode it according to ContentType.
type KeyValueStoreRecord struct {
	// Key is the record key.
	Key string
	// Value is the raw record bytes.
	Value []byte
	// ContentType is the record's MIME type, as reported by the API.
	ContentType string
}

// KeyValueStoreRecordStream is a record retrieved from a key-value store as a stream (see
// [KeyValueStoreClient.GetRecordStream]), for reading a large record incrementally instead of
// buffering it into memory.
type KeyValueStoreRecordStream struct {
	// Key is the record key.
	Key string
	// Value is a stream over the record's raw bytes; the caller must close it when done.
	Value io.ReadCloser
	// ContentType is the record's MIME type, as reported by the API.
	ContentType string
}

// RequestQueue stores URLs to be crawled.
type RequestQueue struct {
	// ID is the unique queue ID.
	ID string `json:"id"`
	// Name is the queue name (empty for unnamed queues).
	Name string `json:"name"`
	// UserID is the ID of the user who owns the queue.
	UserID string `json:"userId"`
	// CreatedAt is when the queue was created.
	CreatedAt *time.Time `json:"createdAt"`
	// ModifiedAt is when the queue was last modified.
	ModifiedAt *time.Time `json:"modifiedAt"`
	// TotalRequestCount is the total number of requests ever added.
	TotalRequestCount int64 `json:"totalRequestCount"`
	// ConsoleURL is the URL of the queue in the Apify Console, normalized.
	ConsoleURL string `json:"consoleUrl"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (q *RequestQueue) UnmarshalJSON(data []byte) error {
	type alias RequestQueue
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(q), known, &q.Extra); err != nil {
		return err
	}
	return normalizeURLField("consoleUrl", &q.ConsoleURL)
}

// RequestQueueRequest is a single request stored in a request queue.
type RequestQueueRequest struct {
	// ID is the unique request ID (assigned by the API; omitted on create).
	ID string `json:"id,omitempty"`
	// URL is the request URL.
	URL string `json:"url"`
	// UniqueKey is the deduplication key for the request.
	UniqueKey string `json:"uniqueKey,omitempty"`
	// Method is the HTTP method (e.g. "GET", "POST").
	Method string `json:"method,omitempty"`
	// UserData is arbitrary user-attached metadata.
	UserData json.RawMessage `json:"userData,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (r *RequestQueueRequest) UnmarshalJSON(data []byte) error {
	type alias RequestQueueRequest
	known := knownJSONKeys(alias{})
	return unmarshalWithExtra(data, (*alias)(r), known, &r.Extra)
}

// RequestQueueOperationInfo is returned when adding or updating a request.
type RequestQueueOperationInfo struct {
	// RequestID is the ID of the affected request.
	RequestID string `json:"requestId"`
	// UniqueKey is the unique key of the affected request. Only the results of a batch add set it.
	UniqueKey string `json:"uniqueKey"`
	// WasAlreadyPresent reports whether the request was already in the queue.
	WasAlreadyPresent bool `json:"wasAlreadyPresent"`
	// WasAlreadyHandled reports whether the request had already been handled.
	WasAlreadyHandled bool `json:"wasAlreadyHandled"`
}

// RequestQueueHead is the head (front) of a request queue.
type RequestQueueHead struct {
	// Limit is the maximum number of requests requested.
	Limit int64 `json:"limit"`
	// HadMultipleClients reports whether multiple clients have accessed the queue.
	HadMultipleClients bool `json:"hadMultipleClients"`
	// Items are the requests at the head of the queue.
	Items []RequestQueueRequest `json:"items"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (h *RequestQueueHead) UnmarshalJSON(data []byte) error {
	type alias RequestQueueHead
	known := knownJSONKeys(alias{})
	return unmarshalWithExtra(data, (*alias)(h), known, &h.Extra)
}

// Schedule automatically starts Actor or task runs at specified times.
type Schedule struct {
	// ID is the unique schedule ID.
	ID string `json:"id"`
	// UserID is the ID of the user who owns the schedule.
	UserID string `json:"userId"`
	// Name is the schedule name.
	Name string `json:"name"`
	// CronExpression is the cron expression governing when the schedule fires.
	CronExpression string `json:"cronExpression"`
	// IsEnabled reports whether the schedule is currently active.
	IsEnabled bool `json:"isEnabled"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (s *Schedule) UnmarshalJSON(data []byte) error {
	type alias Schedule
	known := knownJSONKeys(alias{})
	return unmarshalWithExtra(data, (*alias)(s), known, &s.Extra)
}

// ScheduleInvoked is a single entry of a schedule's invocation log, as returned by
// [ScheduleClient.GetLog].
type ScheduleInvoked struct {
	// Message describes the invocation outcome.
	Message string `json:"message"`
	// Level is the log level (e.g. "INFO", "ERROR").
	Level string `json:"level"`
	// CreatedAt is when the invocation was logged.
	CreatedAt *time.Time `json:"createdAt"`
}

// Webhook notifies an external service when specific events occur.
type Webhook struct {
	// ID is the unique webhook ID.
	ID string `json:"id"`
	// UserID is the ID of the user who owns the webhook.
	UserID string `json:"userId"`
	// RequestURL is the URL the webhook posts to, normalized. Empty for a webhook that is not
	// an HTTP one (the API returns null).
	RequestURL string `json:"requestUrl"`
	// EventTypes are the events that trigger the webhook.
	EventTypes []string `json:"eventTypes"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (w *Webhook) UnmarshalJSON(data []byte) error {
	type alias Webhook
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(w), known, &w.Extra); err != nil {
		return err
	}
	return normalizeURLField("requestUrl", &w.RequestURL)
}

// WebhookDispatch is a single invocation of a webhook.
type WebhookDispatch struct {
	// ID is the unique dispatch ID.
	ID string `json:"id"`
	// WebhookID is the ID of the webhook that produced this dispatch.
	WebhookID string `json:"webhookId"`
	// Webhook is a summary of the webhook as it was when the dispatch was created. Nil if the
	// API does not return it.
	Webhook *WebhookDispatchWebhookSummary `json:"webhook,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (d *WebhookDispatch) UnmarshalJSON(data []byte) error {
	type alias WebhookDispatch
	known := knownJSONKeys(alias{})
	return unmarshalWithExtra(data, (*alias)(d), known, &d.Extra)
}

// WebhookDispatchWebhookSummary is the summary of a webhook embedded in a [WebhookDispatch].
type WebhookDispatchWebhookSummary struct {
	// ID is the ID of the webhook (the API calls the field `_id`).
	ID string `json:"_id"`
	// ActionType is the kind of action the webhook runs, e.g. HTTP request or a Slack message.
	ActionType string `json:"actionType"`
	// IsAdHoc reports whether the webhook was attached to a single run instead of being saved.
	IsAdHoc bool `json:"isAdHoc"`
	// RequestURL is the URL the webhook posts to, normalized. Empty when there is none.
	RequestURL string `json:"requestUrl"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (w *WebhookDispatchWebhookSummary) UnmarshalJSON(data []byte) error {
	type alias WebhookDispatchWebhookSummary
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(w), known, &w.Extra); err != nil {
		return err
	}
	return normalizeURLField("requestUrl", &w.RequestURL)
}

// User is an Apify user account.
type User struct {
	// ID is the unique user ID. Empty in the reduced proxy view of a user.
	ID string `json:"id"`
	// Username is the user's username. Empty in the reduced proxy view of a user.
	Username string `json:"username"`
	// Profile is the user's public profile. Nil if the API does not return it.
	Profile *UserProfile `json:"profile,omitempty"`
	// Extra holds any other fields returned by the API (private details for "me", or the fields
	// of the reduced proxy view).
	Extra Extra `json:"-"`
}

func (u *User) UnmarshalJSON(data []byte) error {
	type alias User
	known := knownJSONKeys(alias{})
	return unmarshalWithExtra(data, (*alias)(u), known, &u.Extra)
}

// UserProfile is the public profile of a [User].
type UserProfile struct {
	// Name is the user's display name.
	Name string `json:"name"`
	// PictureURL is the URL of the user's profile picture, normalized. Nil when there is none.
	PictureURL *string `json:"pictureUrl,omitempty"`
	// WebsiteURL is the URL of the user's website, normalized. Nil when there is none.
	WebsiteURL *string `json:"websiteUrl,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (p *UserProfile) UnmarshalJSON(data []byte) error {
	type alias UserProfile
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(p), known, &p.Extra); err != nil {
		return err
	}
	return errors.Join(
		normalizeOptionalURLField("pictureUrl", &p.PictureURL),
		normalizeOptionalURLField("websiteUrl", &p.WebsiteURL),
	)
}

// ActorStoreListItem is an Actor as listed in the Apify Store.
type ActorStoreListItem struct {
	// ID is the unique Actor ID.
	ID string `json:"id"`
	// Name is the technical name of the Actor.
	Name string `json:"name"`
	// Username is the username of the Actor's owner.
	Username string `json:"username"`
	// Title is the human-readable title.
	Title string `json:"title"`
	// URL is the URL of the Actor's page in the Apify Store, normalized. Nil when there is none.
	URL *string `json:"url,omitempty"`
	// UserPictureURL is the URL of the owner's profile picture, normalized. Nil when there is
	// none.
	UserPictureURL *string `json:"userPictureUrl,omitempty"`
	// Categories are the IDs of the categories the Actor belongs to, for example "AI_AND_ML". Nil
	// when the API reports none.
	Categories []string `json:"categories,omitempty"`
	// Stats are the usage statistics and Apify Store metrics of the Actor.
	Stats StoreActorStats `json:"stats"`
	// IsVerified reports whether the Actor's developer has a verified identity. Nil when the API
	// does not return it.
	IsVerified *bool `json:"isVerified,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

// StoreActorStats are the usage statistics and Apify Store metrics of a Store Actor, as returned
// by the Store endpoint.
type StoreActorStats struct {
	// TotalUsers is the total number of Actor users, including its owner.
	TotalUsers int64 `json:"totalUsers"`
	// TotalRuns is the total number of runs of the Actor. Nil when the API does not return it.
	TotalRuns *int64 `json:"totalRuns,omitempty"`
	// TotalUsers7Days is the number of active users of the Actor in the last 7 days. Nil when the
	// API does not return it.
	TotalUsers7Days *int64 `json:"totalUsers7Days,omitempty"`
	// TotalUsers30Days is the number of active users of the Actor in the last 30 days. Nil when
	// the API does not return it.
	TotalUsers30Days *int64 `json:"totalUsers30Days,omitempty"`
	// TotalUsers90Days is the number of active users of the Actor in the last 90 days. Nil when
	// the API does not return it.
	TotalUsers90Days *int64 `json:"totalUsers90Days,omitempty"`
	// ActorReviewRating is the average rating of the Actor in Apify Store.
	ActorReviewRating float64 `json:"actorReviewRating"`
	// ActorReviewCount is the number of reviews the Actor has received in Apify Store.
	ActorReviewCount int64 `json:"actorReviewCount"`
}

func (a *ActorStoreListItem) UnmarshalJSON(data []byte) error {
	type alias ActorStoreListItem
	known := knownJSONKeys(alias{})
	if err := unmarshalWithExtra(data, (*alias)(a), known, &a.Extra); err != nil {
		return err
	}
	return errors.Join(
		normalizeOptionalURLField("url", &a.URL),
		normalizeOptionalURLField("userPictureUrl", &a.UserPictureURL),
	)
}

// ActorVersion is a single version of an Actor.
type ActorVersion struct {
	// VersionNumber is the version identifier (e.g. "0.1").
	VersionNumber string `json:"versionNumber"`
	// SourceType is how the version's source is provided (e.g. "SOURCE_FILES").
	SourceType string `json:"sourceType"`
	// ActorPath is the Actor's directory inside the uploaded source of a SOURCE_FILES or
	// TARBALL (zip archive) version, relative to the upload root, with "/" separators. Nil when
	// the upload root is the Actor's directory. For a TARBALL version, the API returns it only
	// to users with write access to the Actor.
	ActorPath *string `json:"actorPath,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (v *ActorVersion) UnmarshalJSON(data []byte) error {
	type alias ActorVersion
	known := knownJSONKeys(alias{})
	return unmarshalWithExtra(data, (*alias)(v), known, &v.Extra)
}

// ActorEnvVar is an environment variable attached to an Actor version.
type ActorEnvVar struct {
	// Name is the environment variable name.
	Name string `json:"name"`
	// Value is the environment variable value. It is always sent, since the API requires it
	// when creating or updating a variable (an empty string is a valid value). It is empty in
	// every API response for a secret variable, so set it again before passing such an object to
	// Update.
	Value string `json:"value"`
	// IsSecret reports whether the value is stored as a secret.
	IsSecret *bool `json:"isSecret,omitempty"`
	// Extra holds any other fields returned by the API.
	Extra Extra `json:"-"`
}

func (e *ActorEnvVar) UnmarshalJSON(data []byte) error {
	type alias ActorEnvVar
	known := knownJSONKeys(alias{})
	return unmarshalWithExtra(data, (*alias)(e), known, &e.Extra)
}
