package apify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer is a bytes.Buffer that is safe to read while the redirection writes to it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// logBackend serves a run's log: streamBodies[i] answers the i-th request for the live stream
// (the last one repeats), and fullLog answers the read of the whole log. Run and Actor lookups
// answer the fixed documents below.
type logBackend struct {
	mu            sync.Mutex
	streamBodies  []string
	streamErr     error
	fullLog       string
	streamCalls   int
	fullLogCalls  int
	rawOnStream   bool
	streamChunks  []string // when set, the stream serves these pieces, one per read
	streamTailErr error    // makes the stream fail with this error after its body
	// streamTailErrs makes the i-th stream (the last entry repeats) fail with its error after its
	// body; a nil entry lets that stream end cleanly.
	streamTailErrs []error
	// blockFullLog makes the read of the whole log wait until its request is canceled.
	blockFullLog bool
	// holdStream keeps the live stream open after its body, until the request is canceled.
	holdStream bool
	// holdStreamFrom, when positive, keeps open every stream from the one with this 1-based number
	// on, as holdStream does.
	holdStreamFrom int
	// fullLogFailure, when set, makes the read of the whole log fail with this status after
	// fullLogDelay.
	fullLogFailure int
	fullLogDelay   time.Duration
}

type failingReader struct {
	data io.Reader
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	n, err := r.data.Read(p)
	if errors.Is(err, io.EOF) {
		return n, r.err
	}
	return n, err
}

// holdingReader serves data, then blocks until ctx is done, like an open log stream of a run that
// is still running but logs nothing.
type holdingReader struct {
	data io.Reader
	ctx  context.Context
}

func (r *holdingReader) Read(p []byte) (int, error) {
	n, err := r.data.Read(p)
	if errors.Is(err, io.EOF) && n == 0 {
		<-r.ctx.Done()
		return 0, r.ctx.Err()
	}
	if errors.Is(err, io.EOF) {
		return n, nil
	}
	return n, err
}

// chunkReader serves each of its chunks in a read of its own, like a log stream whose data
// arrives in separate pieces.
type chunkReader struct{ chunks []string }

func (r *chunkReader) Read(p []byte) (int, error) {
	if len(r.chunks) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.chunks[0])
	r.chunks[0] = r.chunks[0][n:]
	if r.chunks[0] == "" {
		r.chunks = r.chunks[1:]
	}
	return n, nil
}

func (b *logBackend) streamRequests() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.streamCalls
}

func (b *logBackend) fullLogReads() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.fullLogCalls
}

func (b *logBackend) Do(req *http.Request) (*http.Response, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ok := func(body io.Reader) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(body)}, nil
	}
	path := req.URL.Path
	switch {
	case strings.HasSuffix(path, "/log"):
		if req.URL.Query().Get("stream") != "" {
			b.rawOnStream = req.URL.Query().Get("raw") == "1"
			if b.streamErr != nil {
				return nil, b.streamErr
			}
			body := b.streamBodies[min(b.streamCalls, len(b.streamBodies)-1)]
			b.streamCalls++
			var reader io.Reader = strings.NewReader(body)
			if b.streamChunks != nil {
				reader = &chunkReader{chunks: append([]string(nil), b.streamChunks...)}
			}
			if b.holdStream || b.holdStreamFrom > 0 && b.streamCalls >= b.holdStreamFrom {
				reader = &holdingReader{data: reader, ctx: req.Context()}
			}
			if b.streamTailErr != nil {
				reader = &failingReader{data: reader, err: b.streamTailErr}
			}
			if len(b.streamTailErrs) > 0 {
				if err := b.streamTailErrs[min(b.streamCalls-1, len(b.streamTailErrs)-1)]; err != nil {
					reader = &failingReader{data: reader, err: err}
				}
			}
			return ok(reader)
		}
		b.fullLogCalls++
		if b.blockFullLog {
			b.mu.Unlock()
			<-req.Context().Done()
			b.mu.Lock()
			return nil, req.Context().Err()
		}
		if b.fullLogFailure != 0 {
			b.mu.Unlock()
			time.Sleep(b.fullLogDelay)
			b.mu.Lock()
			return &http.Response{StatusCode: b.fullLogFailure, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"type":"forbidden","message":"no"}}`))}, nil
		}
		return ok(strings.NewReader(b.fullLog))
	case strings.HasSuffix(path, "/actors/actor1"):
		return ok(strings.NewReader(`{"data":{"id":"actor1","name":"hello-world"}}`))
	case strings.Contains(path, "/actor-runs/"):
		return ok(strings.NewReader(`{"data":{"id":"run1","actId":"actor1","status":"RUNNING"}}`))
	}
	return nil, errors.New("unexpected request " + req.URL.String())
}

const sampleLog = "2026-10-30T10:00:00.000Z ACTOR: Starting\n" +
	"2026-10-30T10:00:01.000Z first line\nsecond line of the same message\n" +
	"2026-10-30T10:00:02.000Z last message\n"

func TestStreamedLogRedirectsMessagesWithThePrefixOfTheActorAndTheRun(t *testing.T) {
	backend := &logBackend{streamBodies: []string{sampleLog}}
	out := &syncBuffer{}
	ctx := context.Background()

	streamed, found, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out})
	if err != nil || !found {
		t.Fatalf("NewStreamedLog: %v, %v, %v", streamed, found, err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "first line") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	const prefix = "hello-world runId:run1 -> "
	want := prefix + "2026-10-30T10:00:00.000Z ACTOR: Starting\n" +
		prefix + "2026-10-30T10:00:01.000Z first line\nsecond line of the same message\n" +
		prefix + "2026-10-30T10:00:02.000Z last message\n"
	if got := out.String(); got != want {
		t.Fatalf("redirected log:\n%q\nwant:\n%q", got, want)
	}
	if !backend.rawOnStream {
		t.Fatal("the raw log must be streamed")
	}
}

func TestStreamedLogPrefixOverrideSkipsTheLookups(t *testing.T) {
	backend := &logBackend{streamBodies: []string{sampleLog}}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, found, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil || !found {
		t.Fatalf("NewStreamedLog: %v, %v, %v", streamed, found, err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "first line") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "2026-10-30T10:00:00.000Z ACTOR: Starting\n") {
		t.Fatalf("an empty prefix is used as it is: %q", out.String())
	}
}

func TestStreamedLogDropsMessagesBeforeTheStartWhenNotFromStart(t *testing.T) {
	future := time.Now().Add(time.Hour).UTC().Format("2006-01-02T15:04:05.000Z")
	log := "2026-10-30T10:00:00.000Z old\n" + future + " new\n"
	backend := &logBackend{streamBodies: []string{log}}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr(""), FromStart: Ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "new") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "old") {
		t.Fatalf("a message logged before the redirection was created must be dropped: %q", out.String())
	}
}

func TestStreamedLogDropsMessagesBeforeSince(t *testing.T) {
	log := "2026-10-30T10:00:00.000Z old\n2026-10-30T10:00:01.000Z newer\n2026-10-30T10:00:02.000Z newest\n"
	backend := &logBackend{streamBodies: []string{log}}
	out := &syncBuffer{}
	ctx := context.Background()
	since := time.Date(2026, 10, 30, 10, 0, 1, 0, time.UTC)
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr(""), Since: &since})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "newest") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "2026-10-30T10:00:01.000Z newer\n2026-10-30T10:00:02.000Z newest\n" {
		t.Fatalf("only the messages from Since on must be redirected: %q", got)
	}
}

func TestStreamedLogSinceTakesPrecedenceOverFromStart(t *testing.T) {
	log := "2026-10-30T10:00:00.000Z old\n2026-10-30T10:00:01.000Z new\n"
	backend := &logBackend{streamBodies: []string{log}}
	out := &syncBuffer{}
	ctx := context.Background()
	since := time.Date(2026, 10, 30, 10, 0, 0, 0, time.UTC)
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr(""), Since: &since, FromStart: Ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "new") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "old") {
		t.Fatalf("Since is before the first message, so it must be redirected: %q", out.String())
	}
}

func TestStreamedLogReportsTheLastRedirectedMessage(t *testing.T) {
	backend := &logBackend{streamBodies: []string{sampleLog}}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := streamed.LastRedirectedAt(); ok {
		t.Fatal("nothing is redirected before the start")
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "last message") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	last, ok := streamed.LastRedirectedAt()
	if want := time.Date(2026, 10, 30, 10, 0, 2, 0, time.UTC); !ok || !last.Equal(want) {
		t.Fatalf("LastRedirectedAt = %v, %v, want %v", last, ok, want)
	}
}

// A stream that is cut off after it delivered data, while the run goes on, is reopened. The
// reopened stream replays the log from its start, and the messages that were already redirected
// are not written again, also those that share a millisecond.
func TestStreamedLogReopensABrokenStreamWithoutRepeatingMessages(t *testing.T) {
	first := "2026-10-30T10:00:00.000Z a\n2026-10-30T10:00:00.000Z b\n2026-10-30T10:00:01.000Z c\n"
	backend := &logBackend{
		streamBodies:   []string{first, first + "2026-10-30T10:00:02.000Z d\n"},
		streamTailErrs: []error{io.ErrUnexpectedEOF, nil},
	}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), " d\n") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	want := "2026-10-30T10:00:00.000Z a\n2026-10-30T10:00:00.000Z b\n2026-10-30T10:00:01.000Z c\n2026-10-30T10:00:02.000Z d\n"
	if got := out.String(); got != want {
		t.Fatalf("every message must be redirected once, in order:\n got %q\nwant %q", got, want)
	}
	if backend.streamCalls != 2 {
		t.Fatalf("expected the broken stream to be reopened once, got %d stream requests", backend.streamCalls)
	}
}

// Stop while a broken stream is waiting to be reopened must not lose the messages that the stream
// had not delivered: Stop reads the whole log, and skips what was redirected already.
func TestStreamedLogStoppedWhileWaitingToReopenReadsTheRestOfTheLog(t *testing.T) {
	ab := "2026-10-30T10:00:00.000Z a\n2026-10-30T10:00:01.000Z b\n"
	full := ab + "2026-10-30T10:00:02.000Z c\n"
	backend := &logBackend{
		streamBodies:   []string{ab, full},
		streamTailErrs: []error{io.ErrUnexpectedEOF, nil},
		fullLog:        full,
	}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return streamed.waitingToReopen() })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	want := "2026-10-30T10:00:00.000Z a\n2026-10-30T10:00:01.000Z b\n2026-10-30T10:00:02.000Z c\n"
	if got := out.String(); got != want {
		t.Fatalf("every message must be redirected once, in order:\n got %q\nwant %q", got, want)
	}
	if backend.fullLogReads() != 1 {
		t.Fatalf("expected one read of the whole log, got %d", backend.fullLogReads())
	}
}

// Stop while the reopened stream is still replaying the messages that were redirected already must
// not lose the messages after them: the stream is cut off by the grace period, and Stop reads the
// whole log, skipping what was redirected.
func TestStreamedLogStoppedWhileTheReopenedStreamReplaysReadsTheRestOfTheLog(t *testing.T) {
	ab := "2026-10-30T10:00:00.000Z a\n2026-10-30T10:00:01.000Z b\n"
	full := ab + "2026-10-30T10:00:02.000Z c\n"
	backend := &logBackend{
		// The reopened stream replays a, and then holds until it is cut off.
		streamBodies:   []string{ab, "2026-10-30T10:00:00.000Z a\n"},
		streamTailErrs: []error{io.ErrUnexpectedEOF, nil},
		holdStreamFrom: 2,
		fullLog:        full,
	}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return backend.streamRequests() == 2 && !streamed.waitingToReopen() })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	want := "2026-10-30T10:00:00.000Z a\n2026-10-30T10:00:01.000Z b\n2026-10-30T10:00:02.000Z c\n"
	if got := out.String(); got != want {
		t.Fatalf("every message must be redirected once, in order:\n got %q\nwant %q", got, want)
	}
	if backend.fullLogReads() != 1 {
		t.Fatalf("expected one read of the whole log, got %d", backend.fullLogReads())
	}
}

// A reopened stream that breaks off before it reaches the last redirected message ends the
// redirection with an error, as it would loop without making progress otherwise.
func TestStreamedLogStopsWhenTheReopenedStreamBreaksOffAgainTooEarly(t *testing.T) {
	first := "2026-10-30T10:00:00.000Z a\n2026-10-30T10:00:01.000Z b\n2026-10-30T10:00:02.000Z c\n"
	backend := &logBackend{
		streamBodies:   []string{first, "2026-10-30T10:00:00.000Z a\n"},
		streamTailErrs: []error{io.ErrUnexpectedEOF},
	}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return backend.streamRequests() == 2 })
	waitFor(t, func() bool { return streamed.stoppedEarly() })
	err = streamed.Stop(ctx)
	if !errors.Is(err, io.ErrUnexpectedEOF) || !strings.Contains(err.Error(), "broke off again") {
		t.Fatalf("expected the error of the second break, got %v", err)
	}
	if got := strings.Count(out.String(), "\n"); got != 2 {
		t.Fatalf("a and b must be redirected once each, got %q", out.String())
	}
}

// A stream that breaks off before it delivered any data is not reopened: its error ends the
// redirection.
func TestStreamedLogDoesNotReopenAStreamThatBrokeBeforeAnyData(t *testing.T) {
	backend := &logBackend{streamBodies: []string{""}, streamTailErrs: []error{io.ErrUnexpectedEOF}}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return streamed.stoppedEarly() })
	if err := streamed.Stop(ctx); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected the error of the stream, got %v", err)
	}
	if backend.streamRequests() != 1 {
		t.Fatalf("expected one stream request, got %d", backend.streamRequests())
	}
}

// The API serves the log of a run that has not logged anything as an empty stream that ends at
// once: the redirection reopens it until the first bytes arrive.
func TestStreamedLogReopensAnEmptyStream(t *testing.T) {
	backend := &logBackend{streamBodies: []string{"", "", sampleLog}}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "first line") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if backend.streamCalls != 3 {
		t.Fatalf("expected the empty stream to be reopened twice, got %d stream requests", backend.streamCalls)
	}
}

// A run that finished before the stream delivered anything is not lost: stopping reads the whole
// log in one request.
func TestStreamedLogStoppedBeforeTheFirstBytesReadsTheWholeLog(t *testing.T) {
	backend := &logBackend{streamBodies: []string{""}, fullLog: sampleLog}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := streamed.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if backend.fullLogCalls != 1 {
		t.Fatalf("expected one read of the whole log, got %d", backend.fullLogCalls)
	}
	if !strings.Contains(out.String(), "last message") || strings.Count(out.String(), "\n") < 4 {
		t.Fatalf("the whole log must be redirected: %q", out.String())
	}
}

func TestStreamedLogFlushesALastLineWithoutAnEndOfLine(t *testing.T) {
	backend := &logBackend{streamBodies: []string{"2026-10-30T10:00:00.000Z one\n2026-10-30T10:00:01.000Z unterminated"}}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr(">")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "unterminated") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != ">2026-10-30T10:00:00.000Z one\n>2026-10-30T10:00:01.000Z unterminated\n" {
		t.Fatalf("got %q", got)
	}
}

func TestStreamedLogStartAndStopMustBePaired(t *testing.T) {
	backend := &logBackend{streamBodies: []string{sampleLog}}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: io.Discard, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Stop(ctx); err == nil {
		t.Fatal("Stop before Start must fail")
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err == nil {
		t.Fatal("a second Start must fail")
	}
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
}

// Two goroutines may call Stop at once: one stops the redirection, the other gets an error
// instead of closing a channel twice.
func TestStreamedLogConcurrentStopDoesNotPanic(t *testing.T) {
	backend := &logBackend{streamBodies: []string{""}, fullLog: sampleLog}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: io.Discard, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	const callers = 8
	results := make(chan error, callers)
	for range callers {
		go func() { results <- streamed.Stop(ctx) }()
	}
	succeeded := 0
	for range callers {
		if <-results == nil {
			succeeded++
		}
	}
	if succeeded != 1 {
		t.Fatalf("exactly one Stop must succeed, %d did", succeeded)
	}
}

// The context of Stop bounds the final read of the whole log, not only the wait for the stream.
func TestStreamedLogStopContextBoundsTheReadOfTheWholeLog(t *testing.T) {
	backend := &logBackend{streamBodies: []string{""}, blockFullLog: true}
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(context.Background(), StreamedLogOptions{Output: io.Discard, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	stopCtx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	started := time.Now()
	err = streamed.Stop(stopCtx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the deadline error of the Stop context, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("Stop must return once its context is done, took %v", elapsed)
	}
}

// Stop with a context that is already done does not turn a log that was redirected completely
// into an error: nothing was cut short.
func TestStreamedLogStopWithADoneContextAfterACompleteLogIsNotAnError(t *testing.T) {
	backend := &logBackend{streamBodies: []string{sampleLog}}
	out := &syncBuffer{}
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(context.Background(), StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "first line") })
	done, cancel := context.WithCancel(context.Background())
	cancel()
	if err := streamed.Stop(done); err != nil {
		t.Fatalf("a complete log is not an error, got %v", err)
	}
}

// A Call whose context ends while it waits does not report a failed redirection after a log that
// was redirected completely.
func TestCallWhoseContextEndsDoesNotReportAFalseRedirectionError(t *testing.T) {
	out := &syncBuffer{}
	backend := &callLogBackend{logBackend: logBackend{streamBodies: []string{sampleLog}, fullLog: sampleLog}, pollDelay: 300 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_, err := testClient(backend, 0).Actor("actor1").Call(ctx, nil, ActorStartOptions{Log: &StreamedLogOptions{Output: out, Prefix: Ptr("")}}, Ptr(int64(0)))
	if err == nil {
		t.Fatal("expected the call to end with the error of its context")
	}
	if strings.Contains(out.String(), "Log redirection stopped due to error") {
		t.Fatalf("a complete log is not a redirection error: %q", out.String())
	}
}

// A failed final read of the whole log is reported even when it fails after the grace period of
// Stop: the log is lost, and the caller must hear of it.
func TestStreamedLogStopReportsAFailedReadOfTheWholeLog(t *testing.T) {
	backend := &logBackend{streamBodies: []string{""}, fullLogFailure: http.StatusForbidden, fullLogDelay: stopGrace + 500*time.Millisecond}
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(context.Background(), StreamedLogOptions{Output: io.Discard, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	err = streamed.Stop(context.Background())
	apiErr, ok := AsAPIError(err)
	if !ok || apiErr.StatusCode != http.StatusForbidden {
		t.Fatalf("expected the 403 of the final read, got %v", err)
	}
}

// Stop with a context that ends while the stream is still open and has delivered lines cuts the
// log off: it returns the error of its context, so a truncated log is not mistaken for a complete
// one.
func TestStreamedLogStopReportsALogCutOffByItsContext(t *testing.T) {
	backend := &logBackend{streamBodies: []string{sampleLog}, holdStream: true}
	out := &syncBuffer{}
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(context.Background(), StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "first line") })
	stopCtx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := streamed.Stop(stopCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the error of the Stop context for a log that was cut off, got %v", err)
	}
}

// A message whose continuation lines arrive in a later read is redirected whole, and so is one
// whose timestamp is split across reads.
func TestStreamedLogKeepsAMessageWhoseLinesArriveInSeparateReads(t *testing.T) {
	backend := &logBackend{streamBodies: []string{""}, holdStream: true, streamChunks: []string{
		"2026-10-30T10:00:00.000Z Error: boom\n    at first (a.js:1)\n",
		"    at second (b.js:2)\n2026-10-30T10:00:01.000Z next\n2026-10-30T10:00:02.000",
		"Z split\n",
	}}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	// The stream stays open: the message before the split timestamp is redirected only if the
	// timestamp is recognized across the two reads, not when the log ends.
	waitFor(t, func() bool { return strings.Contains(out.String(), "next") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	want := "2026-10-30T10:00:00.000Z Error: boom\n    at first (a.js:1)\n    at second (b.js:2)\n2026-10-30T10:00:01.000Z next\n2026-10-30T10:00:02.000Z split\n"
	if got := out.String(); got != want {
		t.Fatalf("redirected log:\n%q\nwant:\n%q", got, want)
	}
}

// Stop promises the messages in flight up to a second: a stream that is still delivering when
// Stop is called is read to its end, not just to the end of the current read.
func TestStreamedLogStopKeepsReadingTheMessagesInFlight(t *testing.T) {
	const lines = 20000
	var log strings.Builder
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&log, "2026-10-30T10:00:00.000Z message %d\n", i)
	}
	backend := &logBackend{streamBodies: []string{log.String()}}
	out := &syncBuffer{}
	ctx := context.Background()
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(ctx, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "message 0\n") })
	if err := streamed.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out.String(), "\n"); got != lines {
		t.Fatalf("redirected %d of %d messages", got, lines)
	}
}

// Without a Stop context to cut it off, a live stream ends after the grace period: that is how a
// redirection ends normally, and it is not an error.
func TestStreamedLogStopOfALiveStreamAfterTheGracePeriodIsNotAnError(t *testing.T) {
	backend := &logBackend{streamBodies: []string{sampleLog}, holdStream: true}
	out := &syncBuffer{}
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(context.Background(), StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "first line") })
	if err := streamed.Stop(context.Background()); err != nil {
		t.Fatalf("a normal stop is not an error, got %v", err)
	}
}

// The context given to Start ends the redirection on purpose, so its end is not an error of Stop,
// whether it ends before Stop or during the final read of the whole log.
func TestStreamedLogStartContextEndingIsNotAnErrorOfStop(t *testing.T) {
	t.Run("before Stop", func(t *testing.T) {
		backend := &logBackend{streamBodies: []string{""}, blockFullLog: true}
		parent, cancelParent := context.WithCancel(context.Background())
		streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(parent, StreamedLogOptions{Output: io.Discard, Prefix: Ptr("")})
		if err != nil {
			t.Fatal(err)
		}
		if err := streamed.Start(parent); err != nil {
			t.Fatal(err)
		}
		cancelParent()
		time.Sleep(50 * time.Millisecond)
		if err := streamed.Stop(context.Background()); err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
	})
	t.Run("during the final read", func(t *testing.T) {
		backend := &logBackend{streamBodies: []string{""}, blockFullLog: true}
		parent, cancelParent := context.WithCancel(context.Background())
		streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(parent, StreamedLogOptions{Output: io.Discard, Prefix: Ptr("")})
		if err != nil {
			t.Fatal(err)
		}
		if err := streamed.Start(parent); err != nil {
			t.Fatal(err)
		}
		stopped := make(chan error, 1)
		go func() { stopped <- streamed.Stop(context.Background()) }()
		waitFor(t, func() bool { return backend.fullLogReads() == 1 })
		cancelParent()
		if err := <-stopped; err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
	})
}

// The end of the context given to Start ends the redirection on purpose: Stop with the same
// context, as Call does, reports no error for an open stream that is cut off by it.
func TestStreamedLogStopAfterTheStartContextEndedIsNotAnError(t *testing.T) {
	backend := &logBackend{streamBodies: []string{sampleLog}, holdStream: true}
	out := &syncBuffer{}
	parent, cancel := context.WithCancel(context.Background())
	streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(parent, StreamedLogOptions{Output: out, Prefix: Ptr("")})
	if err != nil {
		t.Fatal(err)
	}
	if err := streamed.Start(parent); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return strings.Contains(out.String(), "first line") })
	cancel()
	if err := streamed.Stop(parent); err != nil {
		t.Fatalf("the end of the Start context is not an error, got %v", err)
	}
}

// A Call whose context ends while the log stream is still open, and has delivered lines, reports
// no redirection error. It is a smoke test of the whole path: whether the redirection is still
// running when the call stops it depends on timing, so the deterministic guard of this behavior is
// TestStreamedLogStopAfterTheStartContextEndedIsNotAnError.
func TestCallWhoseContextEndsWithAnOpenLogStreamReportsNoError(t *testing.T) {
	for range 10 {
		out := &syncBuffer{}
		backend := &callLogBackend{logBackend: logBackend{streamBodies: []string{sampleLog}, holdStream: true}, pollDelay: time.Minute}
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			defer cancel()
			deadline := time.Now().Add(10 * time.Second)
			for !strings.Contains(out.String(), "first line") && time.Now().Before(deadline) {
				time.Sleep(2 * time.Millisecond)
			}
		}()
		_, err := testClient(backend, 0).Actor("actor1").Call(ctx, nil, ActorStartOptions{Log: &StreamedLogOptions{Output: out, Prefix: Ptr("")}}, Ptr(int64(0)))
		if err == nil {
			t.Fatal("expected the call to end with the error of its context")
		}
		if strings.Contains(out.String(), "Log redirection stopped due to error") {
			t.Fatalf("the end of the context of the call is not a redirection error: %q", out.String())
		}
	}
}

// Stop never returns a bare cancellation: the Start context ending just after the Stop context
// (as Call does) gives either the error of the Stop context or nil.
func TestStreamedLogStopNeverReturnsABareCancellation(t *testing.T) {
	for range 40 {
		backend := &logBackend{streamBodies: []string{""}, blockFullLog: true}
		parent, cancelParent := context.WithCancel(context.Background())
		streamed, _, err := testClient(backend, 0).Run("run1").NewStreamedLog(parent, StreamedLogOptions{Output: io.Discard, Prefix: Ptr("")})
		if err != nil {
			t.Fatal(err)
		}
		if err := streamed.Start(parent); err != nil {
			t.Fatal(err)
		}
		stopCtx, cancelStop := context.WithTimeout(context.Background(), 20*time.Millisecond)
		context.AfterFunc(stopCtx, cancelParent)
		err = streamed.Stop(stopCtx)
		cancelStop()
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected nil or the error of the Stop context, got %v", err)
		}
	}
}

func TestNewStreamedLogOfAMissingRunIsNotFound(t *testing.T) {
	backend := &mockBackend{responses: constant(404, `{"error":{"type":"record-not-found","message":"m"}}`)}
	streamed, found, err := testClient(backend, 0).Run("gone").NewStreamedLog(context.Background(), StreamedLogOptions{})
	if err != nil || found || streamed != nil {
		t.Fatalf("expected (nil, false, nil), got %v, %v, %v", streamed, found, err)
	}
}

// Call redirects the log of the run by default, and the call goes on when the redirection fails.
func TestCallRedirectsTheLogOfTheRun(t *testing.T) {
	out := &syncBuffer{}
	backend := &callLogBackend{logBackend: logBackend{streamBodies: []string{sampleLog}, fullLog: sampleLog}}
	got, err := testClient(backend, 0).Actor("actor1").Call(context.Background(), nil, ActorStartOptions{Log: &StreamedLogOptions{Output: out}}, Ptr(int64(0)))
	if err != nil || got.Status != "SUCCEEDED" {
		t.Fatalf("Call: %+v, %v", got, err)
	}
	if !strings.Contains(out.String(), "hello-world runId:run1 -> 2026-10-30T10:00:02.000Z last message") {
		t.Fatalf("the log must be redirected with the prefix of the Actor and the run: %q", out.String())
	}
}

func TestCallWithDisabledLogRedirectionRequestsNoLog(t *testing.T) {
	backend := &callLogBackend{logBackend: logBackend{streamBodies: []string{sampleLog}, fullLog: sampleLog}}
	_, err := testClient(backend, 0).Actor("actor1").Call(context.Background(), nil, ActorStartOptions{Log: &StreamedLogOptions{Disabled: true}}, Ptr(int64(0)))
	if err != nil {
		t.Fatal(err)
	}
	if backend.streamCalls != 0 || backend.fullLogCalls != 0 {
		t.Fatalf("no log may be requested, got %d stream and %d full reads", backend.streamCalls, backend.fullLogCalls)
	}
}

// A task call redirects the log of its run as an Actor call does, whether the input is a value or a
// stream, and it can turn that off.
func TestTaskCallRedirectsTheLogOfTheRun(t *testing.T) {
	calls := map[string]func(c *ApifyClient, options TaskStartOptions) (ActorRun, error){
		"Call": func(c *ApifyClient, options TaskStartOptions) (ActorRun, error) {
			return c.Task("task1").Call(context.Background(), nil, options, Ptr(int64(0)))
		},
		"CallStream": func(c *ApifyClient, options TaskStartOptions) (ActorRun, error) {
			return c.Task("task1").CallStream(context.Background(), strings.NewReader("{}"), options, Ptr(int64(0)))
		},
	}
	for name, call := range calls {
		t.Run(name+" redirects", func(t *testing.T) {
			out := &syncBuffer{}
			backend := &callLogBackend{logBackend: logBackend{streamBodies: []string{sampleLog}, fullLog: sampleLog}}
			got, err := call(testClient(backend, 0), TaskStartOptions{Log: &StreamedLogOptions{Output: out}})
			if err != nil || got.Status != "SUCCEEDED" {
				t.Fatalf("%s: %+v, %v", name, got, err)
			}
			if !strings.Contains(out.String(), "hello-world runId:run1 -> 2026-10-30T10:00:02.000Z last message") {
				t.Fatalf("the log must be redirected with the prefix of the Actor and the run: %q", out.String())
			}
		})
		t.Run(name+" with the redirection disabled", func(t *testing.T) {
			backend := &callLogBackend{logBackend: logBackend{streamBodies: []string{sampleLog}, fullLog: sampleLog}}
			if _, err := call(testClient(backend, 0), TaskStartOptions{Log: &StreamedLogOptions{Disabled: true}}); err != nil {
				t.Fatal(err)
			}
			if backend.streamCalls != 0 || backend.fullLogCalls != 0 {
				t.Fatalf("no log may be requested, got %d stream and %d full reads", backend.streamCalls, backend.fullLogCalls)
			}
		})
	}
}

func TestATaskCallGoesOnWhenTheLogRedirectionFails(t *testing.T) {
	out := &syncBuffer{}
	backend := &callLogBackend{logBackend: logBackend{streamBodies: []string{sampleLog}, streamErr: errors.New("boom")}, pollDelay: 100 * time.Millisecond}
	got, err := testClient(backend, 0).Task("task1").Call(context.Background(), nil, TaskStartOptions{Log: &StreamedLogOptions{Output: out, Prefix: Ptr("")}}, Ptr(int64(0)))
	if err != nil || got.Status != "SUCCEEDED" {
		t.Fatalf("a failing log redirection must not fail the call: %+v, %v", got, err)
	}
	if !strings.Contains(out.String(), "Log redirection stopped due to error") || !strings.Contains(out.String(), "boom") {
		t.Fatalf("the failure must be reported: %q", out.String())
	}
}

func TestACallGoesOnWhenTheLogRedirectionFails(t *testing.T) {
	out := &syncBuffer{}
	backend := &callLogBackend{logBackend: logBackend{streamBodies: []string{sampleLog}, streamErr: errors.New("boom")}, pollDelay: 100 * time.Millisecond}
	got, err := testClient(backend, 0).Actor("actor1").Call(context.Background(), nil, ActorStartOptions{Log: &StreamedLogOptions{Output: out, Prefix: Ptr("")}}, Ptr(int64(0)))
	if err != nil || got.Status != "SUCCEEDED" {
		t.Fatalf("a failing log redirection must not fail the call: %+v, %v", got, err)
	}
	if !strings.Contains(out.String(), "Log redirection stopped due to error") || !strings.Contains(out.String(), "boom") {
		t.Fatalf("the failure must be reported: %q", out.String())
	}
}

// callLogBackend also serves the start of a run, and answers every poll of it as finished after
// pollDelay, which leaves the log redirection time to run before the call stops it.
type callLogBackend struct {
	logBackend
	pollDelay time.Duration
}

func (b *callLogBackend) Do(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, "/runs") {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":{"id":"run1","actId":"actor1","status":"RUNNING"}}`))}, nil
	}
	if strings.Contains(req.URL.Path, "/actor-runs/") && !strings.HasSuffix(req.URL.Path, "/log") && req.URL.Query().Get("waitForFinish") != "" {
		select {
		case <-time.After(b.pollDelay):
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":{"id":"run1","actId":"actor1","status":"SUCCEEDED"}}`))}, nil
	}
	return b.logBackend.Do(req)
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for the condition")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// One large message must not be scanned again on every read: Stop gives the log only a second.
// The bound is loose, to allow for the race detector.
func TestStreamedLogRedirectsALargeMessageQuickly(t *testing.T) {
	const line = "line 1\n"
	const lines = 4 << 20 / len(line)
	var log strings.Builder
	log.WriteString("2026-10-30T10:00:00.000Z big\n")
	for i := 0; i < lines; i++ {
		log.WriteString(line)
	}
	log.WriteString("2026-10-30T10:00:01.000Z next\n")
	out := &syncBuffer{}
	streamed := &StreamedLog{output: out}
	body := []byte(log.String())

	started := time.Now()
	for len(body) > 0 {
		n := min(logReadChunkBytes, len(body))
		streamed.consume(body[:n])
		body = body[n:]
	}
	streamed.flush()
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("redirecting 4 MiB took %v", elapsed)
	}
	if got := strings.Count(out.String(), "\n"); got != lines+2 {
		t.Fatalf("redirected %d lines, want %d", got, lines+2)
	}
}

// stoppedEarly reports whether the redirection ended by itself and waits for Stop to collect its
// result.
func (s *StreamedLog) stoppedEarly() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.done) > 0
}

// waitingToReopen reports whether the last log stream broke off and no stream was opened since.
func (s *StreamedLog) waitingToReopen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.streamBroken
}
