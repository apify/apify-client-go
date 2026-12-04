package apify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// TaskClient is a client for a specific Actor task.
//
// Tasks are pre-configured Actor runs with stored input. The client provides CRUD methods
// plus convenience helpers to start/call the task and access its input, runs and webhooks.
type TaskClient struct {
	root *ApifyClient
	ctx  *resourceContext
}

func newTaskClient(root *ApifyClient, hc *httpClient, baseURL, id string) *TaskClient {
	return &TaskClient{root: root, ctx: newSingleContext(hc, baseURL, "actor-tasks", id)}
}

// Get fetches the task object. The bool reports whether it exists.
func (c *TaskClient) Get(ctx context.Context) (Task, bool, error) {
	return getResource[Task](ctx, c.ctx, "", NewQueryParams())
}

// Update updates the task with the given fields and returns the updated object.
func (c *TaskClient) Update(ctx context.Context, newFields any) (Task, error) {
	return updateResource[Task](ctx, c.ctx, "", newFields)
}

// Delete deletes the task.
func (c *TaskClient) Delete(ctx context.Context) error {
	return deleteResource(ctx, c.ctx, "")
}

// Publish publishes the task on its public page by setting IsPublic. The Actor must be public, and
// the task must have its PublicConfig. It needs write permission to both the task and its Actor.
// Publishing a published task does nothing. An Actor can have at most 10 published tasks and an
// account at most 100. Apify support can raise both limits.
func (c *TaskClient) Publish(ctx context.Context) (Task, error) {
	return c.Update(ctx, map[string]any{"isPublic": true})
}

// Unpublish removes the task from its public page by clearing IsPublic. PublicConfig is kept, so
// the task can be published again. It needs write permission to both the task and its Actor.
// Unpublishing a task that is not published does nothing.
func (c *TaskClient) Unpublish(ctx context.Context) (Task, error) {
	return c.Update(ctx, map[string]any{"isPublic": false})
}

// TaskStartOptions configures [TaskClient.Start] and [TaskClient.Call]. It is [ActorStartOptions]
// without the fields that the task run endpoint does not accept, `contentType` and
// `forcePermissionLevel`.
type TaskStartOptions struct {
	// Build is the tag or number of the build to run (e.g. "latest", "0.1.2").
	Build *string
	// MemoryMbytes is the memory in megabytes allocated for the run.
	MemoryMbytes *int64
	// TimeoutSecs is the timeout for the run in seconds (0 means no timeout).
	TimeoutSecs *int64
	// WaitForFinish is the maximum seconds to wait server-side for the run to finish (max 60).
	WaitForFinish *int64
	// MaxItems is the maximum number of dataset items to charge (pay-per-result Actors).
	MaxItems *int64
	// MaxTotalChargeUsd is the maximum total charge in USD (pay-per-event Actors).
	MaxTotalChargeUsd *float64
	// RestartOnError, if true, restarts the run if it fails.
	RestartOnError *bool
	// Webhooks are ad-hoc webhooks to attach to this run (base64-encoded JSON).
	Webhooks []any
	// WaitForResources retries the start while the API rejects it for lack of resources. See
	// [ActorStartOptions.WaitForResources].
	WaitForResources *int64
	// Log configures the redirection of the run's log that [TaskClient.Call] and
	// [TaskClient.CallStream] do while they wait (see [StreamedLog]). Nil redirects it to
	// os.Stderr with the default prefix; set Log.Disabled to turn the redirection off. Start and
	// StartStream ignore it.
	Log *StreamedLogOptions
}

func (o TaskStartOptions) apply(q *QueryParams) {
	q.AddString("build", o.Build).
		AddInt("memory", o.MemoryMbytes).
		AddInt("timeout", o.TimeoutSecs).
		AddInt("waitForFinish", o.WaitForFinish).
		AddInt("maxItems", o.MaxItems).
		AddFloat("maxTotalChargeUsd", o.MaxTotalChargeUsd).
		AddBool("restartOnError", o.RestartOnError)
	if encoded := encodeWebhooks(o.Webhooks); encoded != nil {
		q.AddString("webhooks", encoded)
	}
}

// Start starts the task and returns immediately with the created run. input optionally
// overrides the task's stored input (nil to use the stored input).
//
// A start request that times out is not retried: it may already have created the run, and a
// retry would then start a second, billed one.
func (c *TaskClient) Start(ctx context.Context, input any, options TaskStartOptions) (ActorRun, error) {
	return c.startWithTimeout(ctx, input, options, extendForServerWait(c.ctx.mediumTimeout(), options.WaitForFinish))
}

// startWithTimeout is the shared implementation of Start and Call: it starts the task with the
// given timeout for each start request.
func (c *TaskClient) startWithTimeout(ctx context.Context, input any, options TaskStartOptions, timeout time.Duration) (ActorRun, error) {
	params := NewQueryParams()
	options.apply(params)
	body, err := marshalInput(input)
	if err != nil {
		return ActorRun{}, err
	}
	return startWaitingForResources(ctx, options.WaitForResources, func() (ActorRun, error) {
		return postWithBody[ActorRun](ctx, c.ctx.withoutTimeoutRetry(), "runs", params, body, contentTypeJSON, timeout)
	})
}

// StartStream is [TaskClient.Start] with a stream as the input that overrides the task's stored
// input, for a large input that is not held in memory, such as a file. The stream must hold a JSON
// object: the API accepts only that as a task input, and it is sent as application/json.
//
// The stream is sent as it is, once: the request is neither compressed nor retried, since a retry
// would send what the first attempt left of the stream, and a redirect comes back as an error.
// Hence options.WaitForResources is ignored, as the start is never retried. The client closes the
// stream when the call ends, if it is an [io.Closer]. The upload is bound by the "long" timeout
// tier, as the stream may be large.
func (c *TaskClient) StartStream(ctx context.Context, input io.Reader, options TaskStartOptions) (ActorRun, error) {
	return c.startStreamWithTimeout(ctx, input, options, extendForServerWait(c.ctx.longTimeout(), options.WaitForFinish))
}

func (c *TaskClient) startStreamWithTimeout(ctx context.Context, input io.Reader, options TaskStartOptions, timeout time.Duration) (ActorRun, error) {
	params := NewQueryParams()
	options.apply(params)
	return postStream[ActorRun](ctx, c.ctx, "runs", params, input, contentTypeJSON, timeout)
}

// CallStream starts the task with a stream as its input ([TaskClient.StartStream]) and waits for
// it to finish, exactly like [TaskClient.Call] but for a streamed input.
func (c *TaskClient) CallStream(ctx context.Context, input io.Reader, options TaskStartOptions, waitSecs *int64) (ActorRun, error) {
	return c.callAndWait(ctx, options, waitSecs, func(timeout time.Duration) (ActorRun, error) {
		return c.startStreamWithTimeout(ctx, input, options, timeout)
	})
}

// Call starts the task and waits for it to finish. waitSecs bounds the wait, and nil waits
// indefinitely.
//
// While it waits, it redirects the run's log to os.Stderr or options.Log.Output, prefixed with the
// Actor name and the run ID (see [StreamedLog]). Set options.Log.Disabled to turn that off.
//
// The start request and the polls have no timeout of their own, so ctx bounds the whole call.
func (c *TaskClient) Call(ctx context.Context, input any, options TaskStartOptions, waitSecs *int64) (ActorRun, error) {
	return c.callAndWait(ctx, options, waitSecs, func(timeout time.Duration) (ActorRun, error) {
		return c.startWithTimeout(ctx, input, options, timeout)
	})
}

// callAndWait is the shared implementation of Call and CallStream: it starts the run with start,
// which gets the timeout of the start request, and waits for it to finish while it redirects the
// log of the run.
func (c *TaskClient) callAndWait(ctx context.Context, options TaskStartOptions, waitSecs *int64, start func(timeout time.Duration) (ActorRun, error)) (ActorRun, error) {
	run, err := start(noRequestTimeout)
	if err != nil {
		return ActorRun{}, err
	}
	return waitForFinishWithLog(ctx, c.root.Run(run.ID), options.Log, waitSecs)
}

// GetInput fetches the task's stored input.
//
// A 404 here always means the task itself is gone, so it is returned as an error rather than
// swallowed.
func (c *TaskClient) GetInput(ctx context.Context) (json.RawMessage, error) {
	resp, err := getRawRequired(ctx, c.ctx, "input", NewQueryParams(), c.ctx.shortTimeout())
	if err != nil {
		return nil, err
	}
	return resp.body, nil
}

// UpdateInput replaces the task's stored input and returns the updated input.
func (c *TaskClient) UpdateInput(ctx context.Context, input any) (json.RawMessage, error) {
	if c.ctx.idErr != nil {
		return nil, c.ctx.idErr
	}
	data, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	url := c.ctx.subURL("input")
	resp, err := c.ctx.http.call(ctx, http.MethodPut, url, data, contentTypeJSON, c.ctx.shortTimeout())
	if err != nil {
		return nil, err
	}
	return resp.body, nil
}

// LastRun returns a client for the last run of this task, optionally filtered by status
// (e.g. "SUCCEEDED"). Pass an empty status for no filter.
//
// To also filter by run origin, use LastRunWithOptions.
func (c *TaskClient) LastRun(status string) *RunClient {
	return c.LastRunWithOptions(LastRunOptions{Status: status})
}

// LastRunWithOptions returns a client for the last run of this task, optionally filtered by status
// and/or origin. See LastRunOptions.
func (c *TaskClient) LastRunWithOptions(options LastRunOptions) *RunClient {
	client := newRunClient(c.root, c.ctx.http, c.ctx.subURL(""), "runs", "last")
	client.setLastRunParams(options)
	return client
}

// Runs returns a client for this task's run collection.
func (c *TaskClient) Runs() *RunCollectionClient {
	return newRunCollectionClient(c.ctx.http, c.ctx.subURL(""), "runs")
}

// Webhooks returns a client for this task's webhook collection.
func (c *TaskClient) Webhooks() *WebhookCollectionClient {
	return newWebhookCollectionClientWithBase(c.ctx.http, c.ctx.subURL(""))
}
