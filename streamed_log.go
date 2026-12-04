package apify

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// emptyLogStreamRetry is how long a [StreamedLog] waits before it reopens a log stream that
	// delivered nothing: the API serves the log of a run that has not logged anything yet as an
	// empty stream that ends at once. The pause doubles up to emptyLogStreamMaxRetry, which bounds
	// the request rate while a run waits long to start.
	emptyLogStreamRetry    = 500 * time.Millisecond
	emptyLogStreamMaxRetry = 5 * time.Second
	// brokenLogStreamReopen is how long a [StreamedLog] waits before it reopens a log stream that
	// broke off before its end. The API cuts off a stream that has carried no data for several
	// minutes even though the run goes on.
	brokenLogStreamReopen = time.Second
	// stopGrace is how long [StreamedLog.Stop] waits for the messages already in flight before it
	// aborts the log stream.
	stopGrace = time.Second
	// logRedirectPrefixSeparator ends the default message prefix, which names the Actor and the run.
	logRedirectPrefixSeparator = " -> "
	// logTimestampPattern matches the ISO timestamp, 24 characters long, that starts a message.
	logTimestampPattern = `\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z`
	// logMarkerOverlapBytes is the length of a timestamp together with the end of line before it.
	logMarkerOverlapBytes = 25
	// logReadChunkBytes is the size of the buffer the log stream is read through.
	logReadChunkBytes = 32 * 1024
)

// logMessageMarker matches the ISO timestamp that starts every message of an Actor run log. The
// log is split into messages at these markers, so a message that spans several lines (a stack
// trace, say) is redirected as one.
var logMessageMarker = regexp.MustCompile(`(?:\n|^)(` + logTimestampPattern + `)`)

// logMessageStart matches the timestamp that starts a message in the middle of the buffer, with
// the end of line before it.
var logMessageStart = regexp.MustCompile(`\n` + logTimestampPattern)

// StreamedLogOptions configures [RunClient.NewStreamedLog] and, through
// [ActorStartOptions.Log], the log redirection of [ActorClient.Call].
type StreamedLogOptions struct {
	// Disabled turns the log redirection off. It only has an effect in [ActorStartOptions.Log].
	Disabled bool
	// Output receives every redirected message, one per line, prefixed with Prefix. Defaults to
	// os.Stderr. Writes are serialized, so the writer need not be safe for concurrent use.
	Output io.Writer
	// Prefix is written in front of every message. Defaults to "{Actor name} runId:{run ID} -> ",
	// which costs two requests (the run and its Actor); a non-nil Prefix (an empty one included)
	// skips them.
	Prefix *string
	// Since drops the messages logged before this time, and redirects the later ones. Nil
	// redirects the whole log. To continue a redirection after a restart, pass the time of
	// [StreamedLog.LastRedirectedAt] plus one millisecond.
	Since *time.Time
	// FromStart controls whether messages logged before the redirection was created are
	// redirected too (default true). With false, they are dropped. Since takes precedence.
	//
	// Deprecated: Use Since, with the time of the creation of the redirection for the same effect.
	FromStart *bool
}

// StreamedLog redirects the live log of an Actor run to a writer, one prefixed line per message.
// Get one from [RunClient.NewStreamedLog], and begin and end the redirection with
// [StreamedLog.Start] and [StreamedLog.Stop]. Messages logged before Since are skipped. A log that
// is still empty is reopened until it delivers its first bytes. When the log stream is cut off
// while the run is still going, the stream is reopened and the redirection resumes after the last
// redirected message.
type StreamedLog struct {
	log    *LogClient
	output io.Writer
	prefix string
	since  *time.Time

	mu           sync.Mutex // serializes writes to output and guards the fields below
	running      bool
	stopping     bool
	startCtx     context.Context // the context of the Start call, which ends the redirection
	stopCtx      context.Context // the context of the Stop call, which bounds the final read
	cancelStream context.CancelFunc
	wake         chan struct{}
	done         chan error
	buffer       bytes.Buffer
	scanned      int // how much of the buffer was searched for message timestamps

	receivedData bool // whether a log stream has delivered a byte since Start
	streamBroken bool // whether the last log stream broke off, until a new stream is opened
	// lastRedirected is the time of the last redirected message, and lastRedirectedCount how many
	// redirected messages carry it, since several messages can share a millisecond.
	lastRedirected      time.Time
	lastRedirectedCount int
	// A reopened stream replays the messages before replayedUntil, and the first replaySkipCount
	// messages at it, which were already redirected.
	replayedUntil   time.Time
	replaySkipCount int
}

// NewStreamedLog creates the redirection of this run's log, which does nothing until
// [StreamedLog.Start]. With the default prefix it fetches the run and its Actor to name them, and
// the bool reports whether the run exists: it is false (with a nil [StreamedLog]) for a run that
// does not. A non-nil [StreamedLogOptions.Prefix] skips the lookups, so the bool is then always
// true.
func (c *RunClient) NewStreamedLog(ctx context.Context, options StreamedLogOptions) (*StreamedLog, bool, error) {
	prefix := ""
	if options.Prefix != nil {
		prefix = *options.Prefix
	} else {
		run, present, err := getResourceWithTimeout[ActorRun](ctx, c.ctx, "", NewQueryParams(), c.ctx.longTimeout())
		if err != nil || !present {
			return nil, false, err
		}
		actorName := ""
		if run.ActID != "" {
			actorClient := c.root.Actor(run.ActID)
			actor, found, err := getResourceWithTimeout[Actor](ctx, actorClient.ctx, "", NewQueryParams(), actorClient.ctx.longTimeout())
			if err != nil {
				return nil, false, err
			}
			if found {
				actorName = actor.Name
			}
		}
		parts := []string{"runId:" + run.ID}
		if actorName != "" {
			parts = append([]string{actorName}, parts...)
		}
		prefix = strings.Join(parts, " ") + logRedirectPrefixSeparator
	}

	output := options.Output
	if output == nil {
		output = os.Stderr
	}
	since := options.Since
	if since == nil && options.FromStart != nil && !*options.FromStart {
		now := time.Now()
		since = &now
	}
	return &StreamedLog{
		log:    c.Log(),
		output: output,
		prefix: prefix,
		since:  since,
	}, true, nil
}

// LastRedirectedAt returns the time of the last redirected message, and false if nothing has been
// redirected yet. To continue the redirection after a restart, pass it plus one millisecond as
// [StreamedLogOptions.Since].
func (s *StreamedLog) LastRedirectedAt() (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastRedirected, s.lastRedirectedCount > 0
}

// Start begins the redirection in the background. The redirection also ends when ctx is done.
// It returns an error if the redirection is already running.
func (s *StreamedLog) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return errors.New("StreamedLog: already started")
	}
	streamCtx, cancel := context.WithCancel(ctx)
	s.running = true
	s.stopping = false
	s.startCtx = ctx
	s.stopCtx = nil
	s.cancelStream = cancel
	s.wake = make(chan struct{})
	s.done = make(chan error, 1)
	s.buffer.Reset()
	s.scanned = 0
	s.receivedData = false
	s.streamBroken = false
	s.replayedUntil = time.Time{}
	s.replaySkipCount = 0
	go func() {
		s.done <- s.streamLog(ctx, streamCtx)
	}()
	return nil
}

// Stop ends the redirection and returns the error that stopped it early, if any. Messages in
// flight get up to one second. If the stream delivered nothing, a short run that finished before
// the stream connected would be lost, and if the stream was cut off and its replacement has not
// caught up, the messages after the cut would be. In both cases Stop reads the whole log in one
// request and redirects what is missing. ctx bounds the wait, the final read included: when it ends
// first, Stop returns its error, unless the context given to Start ended first, which ends the
// redirection on purpose. It returns an error if the redirection is not running or is already
// stopping.
func (s *StreamedLog) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return errors.New("StreamedLog: not started")
	}
	if s.stopping {
		s.mu.Unlock()
		return errors.New("StreamedLog: already stopping")
	}
	s.stopping = true
	s.stopCtx = ctx
	close(s.wake)
	cancel, done, startCtx := s.cancelStream, s.done, s.startCtx
	s.mu.Unlock()

	timer := time.AfterFunc(stopGrace, cancel)
	defer timer.Stop()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		select {
		case err = <-done: // it finished as the context ended
		default:
			// The redirection is still running: cutting it off loses the rest of the log, which
			// the caller must be able to tell from a complete one.
			cancel()
			if err = <-done; err == nil && startCtx.Err() == nil {
				err = ctx.Err()
			}
		}
	}
	cancel()
	// A read cut short by the context of this call reports a plain cancellation: name the cause.
	if ctxErr := ctx.Err(); ctxErr != nil && errors.Is(err, context.Canceled) {
		err = ctxErr
	}

	s.mu.Lock()
	s.running = false
	s.mu.Unlock()
	return err
}

// finalReadContext returns the context of the final read of the whole log: it ends with the
// context of the redirection and with the one of the Stop call.
func (s *StreamedLog) finalReadContext(parent context.Context) (context.Context, context.CancelFunc) {
	s.mu.Lock()
	stopCtx := s.stopCtx
	s.mu.Unlock()
	readCtx, cancel := context.WithCancel(parent)
	stopWatching := context.AfterFunc(stopCtx, cancel)
	return readCtx, func() {
		stopWatching()
		cancel()
	}
}

// logReadError wraps the failure of the final read of the whole log, which leaves the log
// unredirected. Unlike a stream that is cut on purpose, it is never swallowed.
type logReadError struct{ err error }

func (e *logReadError) Error() string { return e.err.Error() }
func (e *logReadError) Unwrap() error { return e.err }

// isContextError reports whether err is the cancellation or the deadline of a context.
func isContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func (s *StreamedLog) isStopping() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopping
}

// streamLog redirects the log until the stream ends for good. parent is the context of the whole
// redirection, and streamCtx the one of the log stream, which Stop cancels after its grace period.
// It returns nil when the redirection was ended on purpose.
func (s *StreamedLog) streamLog(parent, streamCtx context.Context) error {
	err := s.redirect(parent, streamCtx)
	var lost *logReadError
	if errors.As(err, &lost) && (!isContextError(lost.err) || parent.Err() == nil) {
		// The log was not redirected: the caller must hear of it, unless the cause is the end of
		// the caller's own context, which ends the redirection on purpose.
		return lost.err
	}
	if err != nil && streamCtx.Err() != nil && isContextError(err) {
		return nil // ended on purpose: by Stop, or because the caller's context is done
	}
	return err
}

func (s *StreamedLog) redirect(parent, streamCtx context.Context) error {
	raw := true
	options := LogOptions{Raw: &raw}
	retry := emptyLogStreamRetry

	for !s.isStopping() {
		stream, err := s.log.StreamWithOptions(streamCtx, options)
		if err != nil {
			if s.isStopping() && parent.Err() == nil {
				break // the grace period ended while connecting
			}
			return err
		}
		if stream == nil {
			return nil // the log does not exist
		}
		if s.isStopping() {
			_ = stream.Close()
			break
		}
		s.mu.Lock()
		s.streamBroken = false
		s.mu.Unlock()
		brokeOff, readErr := s.redirectStream(streamCtx, stream)
		_ = stream.Close()
		if readErr != nil {
			s.flush()
			return readErr
		}
		if s.gotData() && !brokeOff && !s.isStopping() {
			// The stream ended after it had delivered data: it carried the whole log of a
			// finished run. A stream that Stop cut off goes on below, as its replay may not
			// have caught up.
			s.flush()
			return nil
		}
		pause := brokenLogStreamReopen
		if !s.gotData() {
			pause = retry
			retry = min(retry*2, emptyLogStreamMaxRetry)
		}
		select {
		case <-time.After(pause):
		case <-s.wake:
		case <-streamCtx.Done():
		}
	}
	if s.needsFinalRead() {
		// Stopped before any stream delivered a byte, or before the log caught up after a stream
		// broke off. The stream's context ends with the grace period, which must not cut this read
		// short: it ends with the context of the caller's Stop instead. The read replays the whole
		// log, so the messages that were already redirected are skipped, as in a reopened stream.
		if s.gotData() {
			s.prepareReopen()
		}
		readCtx, cancelRead := s.finalReadContext(parent)
		body, _, err := s.log.GetBufferWithOptions(readCtx, options)
		cancelRead()
		if err != nil {
			return &logReadError{err: err}
		}
		s.consume(body)
	}
	s.flush()
	return nil
}

func (s *StreamedLog) gotData() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.receivedData
}

// needsFinalRead reports whether Stop has to read the whole log: no stream delivered anything, or
// the last stream broke off and no stream replaced it, or its replacement has not reached the last
// redirected message yet. The messages after the break are still missing then.
func (s *StreamedLog) needsFinalRead() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.receivedData || s.streamBroken || !s.replayedUntil.IsZero() && s.replaySkipCount > 0
}

// redirectStream redirects one log stream until it ends or Stop cuts it off. It reports whether
// the stream broke off and has to be opened again, which only a stream that delivered data
// before can: the error that ended it is returned in the other cases, except when the stream was
// cut off on purpose.
func (s *StreamedLog) redirectStream(streamCtx context.Context, stream io.Reader) (bool, error) {
	err := s.consumeStream(stream)
	if err == nil || streamCtx.Err() != nil {
		return false, nil
	}
	if !s.gotData() || s.isStopping() || !isBrokenStreamRead(err) {
		return false, err
	}
	if !s.replayCaughtUp() {
		return false, fmt.Errorf("the reopened log stream broke off again before it reached the last redirected message: %w", err)
	}
	s.prepareReopen()
	return true, nil
}

// isBrokenStreamRead reports whether err, returned while reading a log stream, means that the
// transport cut the stream off. A timeout counts, since the transport ends a stream that has
// carried no data for a while with one.
func isBrokenStreamRead(err error) bool {
	return isTimeoutError(err) || !isContextError(err)
}

// prepareReopen makes the reopened stream redirect only the messages after the last redirected
// one. The API cannot continue a log stream from a given point, so the reopened stream replays the
// log from its start. The incomplete message in the buffer was not redirected, so it is replayed
// too.
func (s *StreamedLog) prepareReopen() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replayedUntil = s.lastRedirected
	s.replaySkipCount = s.lastRedirectedCount
	s.streamBroken = true
	s.buffer.Reset()
	s.scanned = 0
}

// replayCaughtUp reports whether the current stream got at least as far as the stream before it.
func (s *StreamedLog) replayCaughtUp() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.replayedUntil.IsZero() || s.replaySkipCount == 0
}

// isReplayed reports whether a message of a reopened stream was already redirected before the
// stream was reopened.
func (s *StreamedLog) isReplayed(logged time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.replayedUntil.IsZero() {
		return false
	}
	if logged.Before(s.replayedUntil) {
		return true
	}
	if logged.Equal(s.replayedUntil) && s.replaySkipCount > 0 {
		s.replaySkipCount--
		return true
	}
	s.replayedUntil = time.Time{}
	return false
}

// rememberRedirected records the time of a redirected message.
func (s *StreamedLog) rememberRedirected(logged time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastRedirectedCount > 0 && logged.Equal(s.lastRedirected) {
		s.lastRedirectedCount++
		return
	}
	s.lastRedirected = logged
	s.lastRedirectedCount = 1
}

// consumeStream redirects the messages of stream until the end of the stream or an error, and
// returns that error. Stop ends it by cancelling the stream after its grace period, so the
// messages in flight are not lost.
func (s *StreamedLog) consumeStream(stream io.Reader) error {
	chunk := make([]byte, logReadChunkBytes)
	for {
		n, err := stream.Read(chunk)
		if n > 0 {
			s.mu.Lock()
			s.receivedData = true
			s.mu.Unlock()
			s.consume(chunk[:n])
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// consume adds data to the buffer and redirects every message that is known to be complete: the
// ones followed by the timestamp of the next message. The last message stays in the buffer, since
// its continuation lines (a stack trace, say) may arrive in a later read; [StreamedLog.flush]
// writes it when the log ends. Only the new data is searched for timestamps, so a large message
// is not scanned again on every read.
func (s *StreamedLog) consume(data []byte) {
	from := max(s.scanned-logMarkerOverlapBytes, 0) // a timestamp may be split across reads
	s.buffer.Write(data)
	buffered := s.buffer.Bytes()
	s.scanned = len(buffered)
	found := logMessageStart.FindAllIndex(buffered[from:], -1)
	if len(found) == 0 {
		return
	}
	// The newest timestamp starts the message that stays; everything before it is complete.
	last := from + found[len(found)-1][0]
	if last == 0 {
		return
	}
	complete := string(buffered[:last])
	s.buffer.Next(last)
	s.scanned = s.buffer.Len()
	s.redirectMessages(complete)
}

// flush redirects whatever is left in the buffer when the log ends: the last message, or a last
// line that has no timestamp.
func (s *StreamedLog) flush() {
	text := s.buffer.String()
	s.buffer.Reset()
	s.scanned = 0
	switch {
	case strings.TrimSpace(text) == "":
	case logMessageMarker.MatchString(text):
		s.redirectMessages(text)
	default:
		s.write(strings.TrimSpace(text))
	}
}

// redirectMessages splits text into messages at their timestamps and writes them.
func (s *StreamedLog) redirectMessages(text string) {
	markers := logMessageMarker.FindAllStringSubmatchIndex(text, -1)
	for i, marker := range markers {
		contentEnd := len(text)
		if i+1 < len(markers) {
			contentEnd = markers[i+1][0]
		}
		timestamp := text[marker[2]:marker[3]]
		logged, err := time.Parse(time.RFC3339Nano, timestamp)
		parsed := err == nil
		if parsed && s.isReplayed(logged) {
			continue
		}
		if parsed && s.since != nil && logged.Before(*s.since) {
			continue
		}
		s.write(strings.TrimSpace(timestamp + text[marker[3]:contentEnd]))
		if parsed {
			s.rememberRedirected(logged)
		}
	}
}

// write writes one prefixed message to the output.
func (s *StreamedLog) write(message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = fmt.Fprintf(s.output, "%s%s\n", s.prefix, message)
}

// waitForFinishWithLog waits for the run to finish and redirects its log meanwhile, the way
// [ActorClient.Call] and [TaskClient.Call] do. A failure of the redirection never fails the wait,
// since the run has already started and the caller has to get it.
func waitForFinishWithLog(ctx context.Context, run *RunClient, options *StreamedLogOptions, waitSecs *int64) (ActorRun, error) {
	streamed := startLogRedirection(ctx, run, options)
	finished, err := run.WaitForFinish(ctx, waitSecs)
	stopLogRedirection(ctx, streamed, options)
	return finished, err
}

// startLogRedirection starts redirecting the log of run, as [ActorClient.Call] does by default.
// A failure never fails the call: it is reported to the redirection's output and the call goes on
// without redirected logs. It returns nil when the redirection is disabled or could not start.
func startLogRedirection(ctx context.Context, run *RunClient, options *StreamedLogOptions) *StreamedLog {
	settings := StreamedLogOptions{}
	if options != nil {
		settings = *options
	}
	if settings.Disabled {
		return nil
	}
	streamed, found, err := run.NewStreamedLog(ctx, settings)
	if err == nil && found {
		err = streamed.Start(ctx)
	}
	if err != nil {
		reportLogRedirectionError(settings.Output, err)
		return nil
	}
	if !found {
		return nil // the run is gone: there is no log to redirect
	}
	return streamed
}

// stopLogRedirection ends the redirection started by [startLogRedirection], if there is one.
func stopLogRedirection(ctx context.Context, streamed *StreamedLog, options *StreamedLogOptions) {
	if streamed == nil {
		return
	}
	if err := streamed.Stop(ctx); err != nil {
		var output io.Writer
		if options != nil {
			output = options.Output
		}
		reportLogRedirectionError(output, err)
	}
}

// reportLogRedirectionError tells the user that the log redirection ended early.
func reportLogRedirectionError(output io.Writer, err error) {
	if output == nil {
		output = os.Stderr
	}
	_, _ = fmt.Fprintf(output, "Log redirection stopped due to error: %v\n", err)
}
