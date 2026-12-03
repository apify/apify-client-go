package apify

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// searchIgnoringOffsetBackend plays the Store API, which ignores the offset when a search is set:
// every request for such a search gets the same page of actors.
type searchIgnoringOffsetBackend struct {
	mu   sync.Mutex
	urls []string
}

func (b *searchIgnoringOffsetBackend) Do(req *http.Request) (*http.Response, error) {
	b.mu.Lock()
	b.urls = append(b.urls, req.URL.String())
	b.mu.Unlock()
	const page = `{"data":{"total":2,"offset":0,"count":2,"limit":100,"items":[` +
		`{"id":"a1","name":"one","username":"u","title":"One","stats":{"totalUsers":1}},` +
		`{"id":"a2","name":"two","username":"u","title":"Two","stats":{"totalUsers":2}}]}}`
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(page))}, nil
}

// Search sends one request for the query with the filters and no offset, and returns the Actors
// with the limit of the page, but not the total and the offset that a search fills with the count.
func TestStoreSearchSendsOneRequestAndReturnsItemsAndLimit(t *testing.T) {
	backend := &searchIgnoringOffsetBackend{}
	result, err := testClient(backend, 0).Store().Search(context.Background(), StoreSearchOptions{
		Search:                  "scraper",
		Limit:                   Ptr(int64(5)),
		Category:                Ptr("AI_AND_ML"),
		Username:                Ptr("apify"),
		PricingModel:            Ptr("FREE"),
		IncludeUnrunnableActors: Ptr(true),
		ResponseFormat:          Ptr("agent"),
		IncludeInputSchema:      Ptr(true),
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	var ids []string
	for _, item := range result.Items {
		ids = append(ids, item.ID)
	}
	if strings.Join(ids, ",") != "a1,a2" || result.Limit != 100 {
		t.Errorf("expected Actors a1,a2 with limit 100, got %v with limit %d", ids, result.Limit)
	}
	if len(backend.urls) != 1 {
		t.Fatalf("expected one request, got %v", backend.urls)
	}
	for _, want := range []string{"search=scraper", "limit=5", "category=AI_AND_ML", "username=apify", "pricingModel=FREE", "includeUnrunnableActors=1", "responseFormat=agent", "includeInputSchema=1"} {
		if !strings.Contains(backend.urls[0], want) {
			t.Errorf("expected %q in the request URL, got %s", want, backend.urls[0])
		}
	}
	for _, unwanted := range []string{"offset=", "sortBy="} {
		if strings.Contains(backend.urls[0], unwanted) {
			t.Errorf("did not expect %q in the request URL, got %s", unwanted, backend.urls[0])
		}
	}
}

// An empty query is not a search: the API would answer it with the Store listing.
func TestStoreSearchRejectsAnEmptyQuery(t *testing.T) {
	backend := &searchIgnoringOffsetBackend{}
	if _, err := testClient(backend, 0).Store().Search(context.Background(), StoreSearchOptions{}); err == nil {
		t.Fatal("expected an error for an empty query")
	}
	if len(backend.urls) != 0 {
		t.Errorf("expected no request, got %v", backend.urls)
	}
}

func TestStoreSearchReturnsAPIErrors(t *testing.T) {
	backend := &mockBackend{responses: []mockResponse{{status: 400, body: `{"error":{"type":"invalid-input","message":"unknown category"}}`}}}
	if _, err := testClient(backend, 0).Store().Search(context.Background(), StoreSearchOptions{Search: "x", Category: Ptr("NOPE")}); err == nil {
		t.Fatal("expected the API error")
	}
}

// The iterator pages through the Store with the offset.
func TestStoreIterateAdvancesTheOffset(t *testing.T) {
	backend := &mockBackend{responses: []mockResponse{
		{status: 200, body: `{"data":{"total":3,"offset":0,"count":2,"limit":2,"items":[{"id":"a1"},{"id":"a2"}]}}`},
		{status: 200, body: `{"data":{"total":3,"offset":2,"count":1,"limit":2,"items":[{"id":"a3"}]}}`},
		{status: 200, body: `{"data":{"total":3,"offset":3,"count":0,"limit":2,"items":[]}}`},
	}}
	it := testClient(backend, 0).Store().Iterate(StoreListOptions{}, Ptr(int64(2)))
	count := 0
	for {
		item, err := it.Next(context.Background())
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if item == nil {
			break
		}
		count++
	}
	if count != 3 || !strings.Contains(backend.lastURL, "offset=3") {
		t.Errorf("expected 3 actors paged by offset, got %d, last URL %s", count, backend.lastURL)
	}
}

func TestStoreListSendsIncludeInputSchema(t *testing.T) {
	backend := &mockBackend{responses: okData()}
	client := testClient(backend, 0)
	if _, err := client.Store().List(context.Background(), StoreListOptions{IncludeInputSchema: Ptr(true)}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(backend.lastURL, "includeInputSchema=1") {
		t.Errorf("expected includeInputSchema=1, got %q", backend.lastURL)
	}
	if _, err := client.Store().List(context.Background(), StoreListOptions{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(backend.lastURL, "includeInputSchema") {
		t.Errorf("includeInputSchema must be omitted when unset, got %q", backend.lastURL)
	}
}
