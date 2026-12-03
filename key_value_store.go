package apify

import (
	"context"
	"encoding/json"
	"io"
)

// ListKeysOptions configures [KeyValueStoreClient.ListKeys].
type ListKeysOptions struct {
	// Limit is the maximum number of keys to return.
	Limit *int64
	// ExclusiveStartKey lists keys after this one (for pagination).
	ExclusiveStartKey *string
	// Prefix restricts the listing to keys with this prefix.
	Prefix *string
	// Collection restricts the listing to a named collection of keys.
	Collection *string
	// Signature is a pre-shared URL signature granting access without an API token.
	Signature *string
}

func (o ListKeysOptions) apply(q *QueryParams) {
	q.AddInt("limit", o.Limit).
		AddString("exclusiveStartKey", o.ExclusiveStartKey).
		AddString("prefix", o.Prefix).
		AddString("collection", o.Collection).
		AddString("signature", o.Signature)
}

// GetRecordOptions configures [KeyValueStoreClient.GetRecordWithOptions].
type GetRecordOptions struct {
	// Attachment, if set, controls the Content-Disposition: attachment behaviour.
	Attachment *bool
	// Signature is a pre-shared URL signature granting access without an API token.
	Signature *string
}

func (o GetRecordOptions) apply(q *QueryParams) {
	q.AddBool("attachment", o.Attachment).AddString("signature", o.Signature)
}

// KeyValueStoreClient is a client for a specific key-value store (and run-nested variants).
type KeyValueStoreClient struct {
	ctx *resourceContext
}

func newKeyValueStoreClient(hc *httpClient, baseURL, resourcePath, id string) *KeyValueStoreClient {
	return &KeyValueStoreClient{ctx: newSingleContext(hc, baseURL, resourcePath, id)}
}

// newKeyValueStoreNestedClient creates a client for a run's default key-value store.
func newKeyValueStoreNestedClient(hc *httpClient, base, subPath string) *KeyValueStoreClient {
	return &KeyValueStoreClient{ctx: newCollectionContext(hc, base, subPath)}
}

// withPublicBase sets the public origin used when building shareable URLs.
func (c *KeyValueStoreClient) withPublicBase(publicBaseURL string) *KeyValueStoreClient {
	c.ctx = c.ctx.withPublicOrigin(publicBaseURL)
	return c
}

// Get fetches the store metadata. The bool reports whether it exists.
func (c *KeyValueStoreClient) Get(ctx context.Context) (KeyValueStore, bool, error) {
	return getResource[KeyValueStore](ctx, c.ctx, "", NewQueryParams())
}

// Update updates the store metadata, such as its name, and returns the updated store.
func (c *KeyValueStoreClient) Update(ctx context.Context, newFields any) (KeyValueStore, error) {
	return updateResourceWithTimeout[KeyValueStore](ctx, c.ctx, "", newFields, c.ctx.longTimeout())
}

// Delete deletes the store.
func (c *KeyValueStoreClient) Delete(ctx context.Context) error {
	return deleteResource(ctx, c.ctx, "")
}

// ListKeys lists the keys stored in this key-value store.
func (c *KeyValueStoreClient) ListKeys(ctx context.Context, options ListKeysOptions) (KeyValueStoreKeysPage, error) {
	params := NewQueryParams()
	options.apply(params)
	return getResourceRequired[KeyValueStoreKeysPage](ctx, c.ctx, "keys", params, c.ctx.mediumTimeout())
}

// IterateKeys returns an iterator over the keys of the store, fetching one page at a time. The
// Limit of the options caps the total number of keys, and nil or 0 means all of them. chunkSize
// is the page size, nil for the default. Prefix, Collection and Signature filter every page, and
// ExclusiveStartKey is the key to start after. Keys are paginated by cursor, so it does not use
// [ListIterator].
func (c *KeyValueStoreClient) IterateKeys(options ListKeysOptions, chunkSize *int64) *KeyValueStoreKeysIterator {
	return &KeyValueStoreKeysIterator{client: c, options: options, chunkSize: chunkSize, nextStartKey: options.ExclusiveStartKey}
}

// KeyValueStoreKeysIterator lazily iterates over a key-value store's keys, fetching one page at
// a time via the cursor-based listing endpoint. Obtain one from KeyValueStoreClient.IterateKeys
// and drain it by calling Next until it returns (nil, nil).
type KeyValueStoreKeysIterator struct {
	client    *KeyValueStoreClient
	options   ListKeysOptions
	chunkSize *int64 // per-page size (nil or <=0 means the server default)

	buffer       []KeyValueStoreKey
	pos          int
	nextStartKey *string // cursor for the next page (nil once the API reports no more keys)
	capped       bool    // whether a total-item cap (options.Limit) is in effect
	remaining    int64   // items the total-item cap still allows; only meaningful when capped
	started      bool
	exhausted    bool
}

// Next returns the next key, or (nil, nil) when the iterator is exhausted (no more keys or the
// total-item cap is reached). It calls the API for another page only when the current in-memory
// page is used up.
func (it *KeyValueStoreKeysIterator) Next(ctx context.Context) (*KeyValueStoreKey, error) {
	for it.pos >= len(it.buffer) {
		if it.exhausted {
			return nil, nil
		}
		if err := it.fetchPage(ctx); err != nil {
			return nil, err
		}
	}
	key := it.buffer[it.pos]
	it.pos++
	return &key, nil
}

// fetchPage loads the next page of keys into the buffer, advancing the cursor and the remaining
// cap. The per-page limit is the smaller of the remaining total cap and the requested chunk
// size, so the final page is never over-fetched.
func (it *KeyValueStoreKeysIterator) fetchPage(ctx context.Context) error {
	// Initialize the total-item cap on the first fetch, so the very first page is also bounded
	// by options.Limit (not just the chunk size).
	if !it.started {
		it.started = true
		if l := it.options.Limit; l != nil && *l > 0 {
			it.capped = true
			it.remaining = *l
		}
	}

	opts := it.options
	opts.ExclusiveStartKey = it.nextStartKey

	// capLeft is how many items the total cap still allows (0 = "no cap", treated as unset when
	// combined with the chunk size).
	var capLeft int64
	if it.capped {
		capLeft = it.remaining
	}
	opts.Limit = pageLimitPtr(minForLimitParam(capLeft, it.chunkVal()))

	page, err := it.client.ListKeys(ctx, opts)
	if err != nil {
		return err
	}
	n := int64(len(page.Items))
	it.buffer = page.Items
	it.pos = 0

	if page.NextExclusiveStartKey != "" {
		it.nextStartKey = &page.NextExclusiveStartKey
	} else {
		it.nextStartKey = nil
	}

	if it.capped {
		it.remaining -= n
	}

	// Stop when the API returns an empty page, reports no more keys (not truncated / no next
	// cursor), or the total-item cap has been reached. The `<= 0` form guards against a server
	// that ever over-returns past the requested cap. The cap is only consulted when capped, so
	// uncapped iteration ends solely on the cursor/empty-page conditions.
	if n == 0 || !page.IsTruncated || it.nextStartKey == nil || (it.capped && it.remaining <= 0) {
		it.exhausted = true
	}
	return nil
}

// chunkVal returns the per-page size as a plain int64 (0 when unset, i.e. server default).
func (it *KeyValueStoreKeysIterator) chunkVal() int64 {
	if it.chunkSize == nil || *it.chunkSize < 0 {
		return 0
	}
	return *it.chunkSize
}

// RecordExists reports whether a record with the given key exists.
func (c *KeyValueStoreClient) RecordExists(ctx context.Context, key string) (bool, error) {
	safeKey, err := safePathSegment(key)
	if err != nil {
		return false, err
	}
	return headExists(ctx, c.ctx, "records/"+safeKey, NewQueryParams())
}

// GetRecord fetches a record by key, or returns (nil, false, nil) if there is none. The value is
// the raw bytes. It requests the record as an attachment, so the API returns the bytes instead
// of redirecting. Use [KeyValueStoreClient.GetRecordWithOptions] to change that.
func (c *KeyValueStoreClient) GetRecord(ctx context.Context, key string) (*KeyValueStoreRecord, bool, error) {
	return c.GetRecordWithOptions(ctx, key, GetRecordOptions{Attachment: ptrBool(true)})
}

// ptrBool returns a pointer to b. Tiny helper so GetRecord can default attachment=true.
func ptrBool(b bool) *bool { return &b }

// GetRecordWithOptions fetches a record with explicit options (attachment, signature).
func (c *KeyValueStoreClient) GetRecordWithOptions(ctx context.Context, key string, options GetRecordOptions) (*KeyValueStoreRecord, bool, error) {
	safeKey, err := safePathSegment(key)
	if err != nil {
		return nil, false, err
	}
	params := NewQueryParams()
	options.apply(params)
	resp, err := getRaw(ctx, c.ctx, "records/"+safeKey, params)
	if err != nil {
		return nil, false, err
	}
	if resp == nil {
		return nil, false, nil
	}
	return &KeyValueStoreRecord{
		Key:         key,
		Value:       resp.body,
		ContentType: resp.header.Get("Content-Type"),
	}, true, nil
}

// GetRecordStream is [KeyValueStoreClient.GetRecord], but returns the value as a stream instead of
// buffering it into memory, so a large record can be read incrementally. The caller is responsible
// for closing the returned stream.
func (c *KeyValueStoreClient) GetRecordStream(ctx context.Context, key string) (*KeyValueStoreRecordStream, bool, error) {
	return c.GetRecordStreamWithOptions(ctx, key, GetRecordOptions{Attachment: ptrBool(true)})
}

// GetRecordStreamWithOptions fetches a record as a stream with explicit options (attachment,
// signature). See [KeyValueStoreClient.GetRecordStream].
func (c *KeyValueStoreClient) GetRecordStreamWithOptions(ctx context.Context, key string, options GetRecordOptions) (*KeyValueStoreRecordStream, bool, error) {
	safeKey, err := safePathSegment(key)
	if err != nil {
		return nil, false, err
	}
	params := NewQueryParams()
	options.apply(params)
	// true: a record lookup by key is unambiguous regardless of how the store client itself was
	// reached, matching GetRecordWithOptions's use of getRaw above.
	body, header, err := streamRaw(ctx, c.ctx, "records/"+safeKey, params, true)
	if err != nil {
		return nil, false, err
	}
	if body == nil {
		return nil, false, nil
	}
	return &KeyValueStoreRecordStream{
		Key:         key,
		Value:       body,
		ContentType: header.Get("Content-Type"),
	}, true, nil
}

// SetRecordRaw stores a record with raw bytes and the given content type. The bytes are sent as
// they are, whatever the content type: the client neither parses nor converts them, so a value
// stored as application/json must already be valid JSON.
func (c *KeyValueStoreClient) SetRecordRaw(ctx context.Context, key string, value []byte, contentType string) error {
	return c.setRecord(ctx, key, value, contentType, "", false, false)
}

// SetRecordRawWithEncoding is [KeyValueStoreClient.SetRecordRaw] for a value that is already
// compressed. contentEncoding, such as "gzip", "br", "zstd" or "deflate", is sent as the
// Content-Encoding header, and the value is uploaded as it is, without the client's own
// compression.
func (c *KeyValueStoreClient) SetRecordRawWithEncoding(ctx context.Context, key string, value []byte, contentType, contentEncoding string) error {
	return c.setRecord(ctx, key, value, contentType, contentEncoding, true, false)
}

// SetRecordStream stores a record whose value is read from a stream, for a large value that is not
// held in memory, such as a file. The stream is sent as it is, once: the request is neither
// compressed nor retried, since a retry would send what the first attempt left of the stream, and
// a redirect comes back as an error. The client closes the stream when the call ends, if it is an
// [io.Closer]. To upload with retries, read the value into bytes and use
// [KeyValueStoreClient.SetRecordRaw].
func (c *KeyValueStoreClient) SetRecordStream(ctx context.Context, key string, value io.Reader, contentType string) error {
	return c.setRecordStream(ctx, key, value, contentType, "")
}

// SetRecordStreamWithEncoding is [KeyValueStoreClient.SetRecordStream] for a stream that is
// already compressed. contentEncoding, such as "gzip", "br", "zstd" or "deflate", is sent as the
// Content-Encoding header.
func (c *KeyValueStoreClient) SetRecordStreamWithEncoding(ctx context.Context, key string, value io.Reader, contentType, contentEncoding string) error {
	return c.setRecordStream(ctx, key, value, contentType, contentEncoding)
}

func (c *KeyValueStoreClient) setRecordStream(ctx context.Context, key string, value io.Reader, contentType, contentEncoding string) error {
	safeKey, err := safePathSegment(key)
	if err != nil {
		closeStream(value)
		return err
	}
	return putStream(ctx, c.ctx, "records/"+safeKey, NewQueryParams(), value, contentType, contentEncoding)
}

// setRecord is the shared implementation of the SetRecord methods. preEncoded sends value exactly
// as given under contentEncoding (which may be empty), skipping the client's own request
// compression; doNotRetryTimeouts makes an upload attempt that timed out fail at once.
func (c *KeyValueStoreClient) setRecord(ctx context.Context, key string, value []byte, contentType, contentEncoding string, preEncoded, doNotRetryTimeouts bool) error {
	safeKey, err := safePathSegment(key)
	if err != nil {
		return err
	}
	resource := c.ctx
	if doNotRetryTimeouts {
		resource = resource.withoutTimeoutRetry()
	}
	subPath := "records/" + safeKey
	if preEncoded {
		return putRawWithEncoding(ctx, resource, subPath, NewQueryParams(), value, contentType, contentEncoding)
	}
	return putRaw(ctx, resource, subPath, NewQueryParams(), value, contentType)
}

// SetRecordOptions configures [KeyValueStoreClient.SetRecordRawWithOptions] and
// [KeyValueStoreClient.SetRecordJSONWithOptions].
type SetRecordOptions struct {
	// ContentEncoding, when not empty (e.g. "gzip", "br", "zstd", "deflate"), says the value is already
	// compressed under that encoding: it is uploaded exactly as given, with the Content-Encoding
	// header, and the client's own request compression is skipped. See
	// [KeyValueStoreClient.SetRecordRawWithEncoding].
	ContentEncoding string
	// DoNotRetryTimeouts, if true, makes an upload attempt that times out fail at once instead of
	// being retried (other failures are still retried). Use it when storing the record twice would
	// be harmful.
	DoNotRetryTimeouts bool
}

// SetRecordRawWithOptions is like [KeyValueStoreClient.SetRecordRaw], with the per-call
// [SetRecordOptions].
func (c *KeyValueStoreClient) SetRecordRawWithOptions(ctx context.Context, key string, value []byte, contentType string, options SetRecordOptions) error {
	return c.setRecord(ctx, key, value, contentType, options.ContentEncoding, options.ContentEncoding != "", options.DoNotRetryTimeouts)
}

// SetRecordJSON stores a record holding the JSON serialization of value.
func (c *KeyValueStoreClient) SetRecordJSON(ctx context.Context, key string, value any) error {
	return c.SetRecordJSONWithOptions(ctx, key, value, SetRecordOptions{})
}

// SetRecordJSONWithOptions is like [KeyValueStoreClient.SetRecordJSON], with the per-call
// [SetRecordOptions].
func (c *KeyValueStoreClient) SetRecordJSONWithOptions(ctx context.Context, key string, value any, options SetRecordOptions) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.SetRecordRawWithOptions(ctx, key, data, contentTypeJSONCharset, options)
}

// DeleteRecord deletes a record by key.
func (c *KeyValueStoreClient) DeleteRecord(ctx context.Context, key string) error {
	safeKey, err := safePathSegment(key)
	if err != nil {
		return err
	}
	return deleteResourceAlways(ctx, c.ctx, "records/"+safeKey)
}

// getForPublicURL fetches the store to read its URL signing secret.
func (c *KeyValueStoreClient) getForPublicURL(ctx context.Context) (KeyValueStore, bool, error) {
	return getResourceWithTimeout[KeyValueStore](ctx, c.ctx, "", NewQueryParams(), c.ctx.longTimeout())
}

// GetRecordPublicURL returns a public URL of the record. If the store has a URL signing secret key,
// the URL is signed, so it works without a token. The URL uses the configured public base URL.
func (c *KeyValueStoreClient) GetRecordPublicURL(ctx context.Context, key string) (string, error) {
	safeKey, err := safePathSegment(key)
	if err != nil {
		return "", err
	}
	params := NewQueryParams()
	store, present, err := c.getForPublicURL(ctx)
	if err != nil {
		return "", err
	}
	if present {
		if secret := extractString(store.Extra, urlSigningSecretExtraKey); secret != "" {
			sig := createHmacSignature(secret, key)
			params.AddString("signature", &sig)
		}
	}
	return c.ctx.mergedParams(params).applyToURL(c.ctx.publicURL("records/" + safeKey)), nil
}

// CreateKeysPublicURL builds a public URL for listing this store's keys.
//
// As with GetRecordPublicURL, a signature is appended for private stores. expiresInSecs
// optionally bounds the validity of a signed URL (nil for non-expiring); it must be positive, and
// a zero or negative value is an error returned before any request is sent.
//
// The signature grants access to the list of all keys of the store until it expires.
func (c *KeyValueStoreClient) CreateKeysPublicURL(ctx context.Context, expiresInSecs *int64) (string, error) {
	if err := validateExpiresInSecs(expiresInSecs); err != nil {
		return "", err
	}
	params := NewQueryParams()
	store, present, err := c.getForPublicURL(ctx)
	if err != nil {
		return "", err
	}
	if present {
		if secret := extractString(store.Extra, urlSigningSecretExtraKey); secret != "" {
			sig := signStorageContent(secret, store.ID, expiresInSecs)
			params.AddString("signature", &sig)
		}
	}
	return c.ctx.mergedParams(params).applyToURL(c.ctx.publicURL("keys")), nil
}
