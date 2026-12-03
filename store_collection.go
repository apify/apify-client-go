package apify

import (
	"context"
	"errors"
)

// StoreListOptions configures [StoreCollectionClient.List] and [StoreCollectionClient.Iterate],
// which go through the whole Store in Store order. To find Actors by a text query, use
// [StoreCollectionClient.Search] instead.
type StoreListOptions struct {
	// Offset is the number of Actors to skip.
	Offset *int64
	// Limit is the maximum number of Actors to return. The default and the maximum are 1000.
	Limit *int64
	// Category filters Actors by category. It takes one or more category IDs, separated by commas
	// and case-insensitive, and an Actor must match all of them (for example "AI_AND_ML"). An
	// unknown category makes the API answer with a 400 error.
	Category *string
	// Username filters Actors by owner username.
	Username *string
	// PricingModel filters Actors by pricing model (e.g. "FREE", "PAY_PER_EVENT").
	PricingModel *string
	// IncludeUnrunnableActors, if true, turns off the safety filter that leaves out Actors that
	// are not safe to run automatically, such as those of developers without a verified identity
	// and Actors with full permissions that have few users.
	IncludeUnrunnableActors *bool
	// ResponseFormat controls the shape of the response: "full" (the default) returns every field,
	// and "agent" a reduced field set for LLM consumers, in which URL, UserPictureURL, IsVerified
	// and the optional Stats counts are nil.
	ResponseFormat *string
	// IncludeInputSchema, if true, adds to each listed Actor an inputSchema field with a compact
	// version of its default build's input schema (property types and required properties only).
	// With it set, the API defaults Limit to 10 and does not accept a larger one.
	IncludeInputSchema *bool
}

func (o StoreListOptions) apply(q *QueryParams) {
	q.AddInt("offset", o.Offset).
		AddInt("limit", o.Limit).
		AddString("category", o.Category).
		AddString("username", o.Username).
		AddString("pricingModel", o.PricingModel).
		AddBool("includeUnrunnableActors", o.IncludeUnrunnableActors).
		AddString("responseFormat", o.ResponseFormat).
		AddBool("includeInputSchema", o.IncludeInputSchema)
}

// StoreSearchOptions configures [StoreCollectionClient.Search]. There is no offset, as the API
// ignores it for a search.
type StoreSearchOptions struct {
	// Search is the text to search for. It is required and cannot be empty, as the API answers an
	// empty query with the Store listing, which is not a search.
	Search string
	// Limit is the maximum number of Actors to return. The API returns at most 100 Actors for a
	// search, which is also the default, and reduces a larger value to 100.
	Limit *int64
	// Category filters Actors by category. It takes one or more category IDs, separated by commas
	// and case-insensitive, and an Actor must match all of them (for example "AI_AND_ML"). An
	// unknown category makes the API answer with a 400 error.
	Category *string
	// Username filters Actors by owner username.
	Username *string
	// PricingModel filters Actors by pricing model (e.g. "FREE", "PAY_PER_EVENT").
	PricingModel *string
	// IncludeUnrunnableActors, if true, turns off the safety filter that leaves out Actors that
	// are not safe to run automatically, such as those of developers without a verified identity
	// and Actors with full permissions that have few users.
	IncludeUnrunnableActors *bool
	// ResponseFormat controls the shape of the response: "full" (the default) returns every field,
	// and "agent" a reduced field set for LLM consumers, in which URL, UserPictureURL, IsVerified
	// and the optional Stats counts are nil.
	ResponseFormat *string
	// IncludeInputSchema, if true, adds to each found Actor an inputSchema field with a compact
	// version of its default build's input schema (property types and required properties only).
	// With it set, the API defaults Limit to 10 and does not accept a larger one.
	IncludeInputSchema *bool
}

func (o StoreSearchOptions) apply(q *QueryParams) {
	StoreListOptions{
		Limit:                   o.Limit,
		Category:                o.Category,
		Username:                o.Username,
		PricingModel:            o.PricingModel,
		IncludeUnrunnableActors: o.IncludeUnrunnableActors,
		ResponseFormat:          o.ResponseFormat,
		IncludeInputSchema:      o.IncludeInputSchema,
	}.apply(q)
	q.AddString("search", &o.Search)
}

// StoreSearchResult is the single page of results that [StoreCollectionClient.Search] returns.
type StoreSearchResult struct {
	// Items are the Actors that match the query, best match first.
	Items []ActorStoreListItem
	// Limit is the maximum number of Actors the API allowed in this result: the requested limit,
	// or the API's maximum when no limit or a larger one was requested. With len(Items) equal to
	// it, more Actors may match the query than were returned.
	Limit int64
}

// StoreCollectionClient is a client for browsing and searching the Apify Store (GET /v2/store).
// The API serves the Store in two ways, and this client has a method for each:
// [StoreCollectionClient.List] and [StoreCollectionClient.Iterate] go through the whole Store in
// Store order, page by page, and [StoreCollectionClient.Search] returns the Actors that match a
// query best, as a single page.
type StoreCollectionClient struct {
	ctx *resourceContext
}

func newStoreCollectionClient(hc *httpClient, baseURL string) *StoreCollectionClient {
	return &StoreCollectionClient{ctx: newCollectionContext(hc, baseURL, "store")}
}

// List returns a single page of Store Actors in Store order, matching the filters of the options.
// To find Actors by a text query, use [StoreCollectionClient.Search].
func (c *StoreCollectionClient) List(ctx context.Context, options StoreListOptions) (PaginationList[ActorStoreListItem], error) {
	params := NewQueryParams()
	options.apply(params)
	return listResource[ActorStoreListItem](ctx, c.ctx, "", params)
}

// StoreActorIterator lazily iterates over Apify Store Actors, fetching one page at a time.
// It is the generic [ListIterator] specialized to Store Actors; drain it with Next.
type StoreActorIterator = ListIterator[ActorStoreListItem]

// Iterate returns a lazy iterator over the Store Actors in Store order, matching the filters of
// the options, fetching pages on demand. The options' Limit caps the total number of Actors
// yielded (unset means all); the page size is chunkSize (nil for the server default). To find
// Actors by a text query, use [StoreCollectionClient.Search].
func (c *StoreCollectionClient) Iterate(options StoreListOptions, chunkSize *int64) *StoreActorIterator {
	return newListIterator(options.Limit, chunkSize, offsetVal(options.Offset), func(ctx context.Context, offset, limit int64) (PaginationList[ActorStoreListItem], error) {
		opts := options
		opts.Offset = &offset
		opts.Limit = pageLimitPtr(limit)
		return c.List(ctx, opts)
	})
}

// Search returns the Store Actors that match the query best, best match first.
//
// The API answers a search with a single page of at most 100 Actors. There is no next page and no
// way to skip results, and the API does not report how many Actors match the query in total. A
// result that holds as many Actors as [StoreSearchResult.Limit] can therefore be cut off: narrow
// it down with a more specific query or with the Category, Username and PricingModel options. To
// go through the whole Store, use [StoreCollectionClient.List] or [StoreCollectionClient.Iterate].
//
// It returns an error, without sending a request, if options.Search is empty.
func (c *StoreCollectionClient) Search(ctx context.Context, options StoreSearchOptions) (StoreSearchResult, error) {
	if options.Search == "" {
		return StoreSearchResult{}, errors.New("StoreCollectionClient.Search: Search must not be empty")
	}
	params := NewQueryParams()
	options.apply(params)
	page, err := listResource[ActorStoreListItem](ctx, c.ctx, "", params)
	if err != nil {
		return StoreSearchResult{}, err
	}
	// The response has the shape of a listing page, but a search fills its total with the number of
	// Actors returned and its offset with zero, whatever the query matches. They are left out, as
	// they would read as the number of matches and a position to continue from.
	return StoreSearchResult{Items: page.Items, Limit: page.Limit}, nil
}
