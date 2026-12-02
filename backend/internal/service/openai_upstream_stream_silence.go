package service

import (
	"io"
	"time"
)

type rawChatScanEvent struct {
	line       string
	err        error
	beforeRead chan struct{}
}

// Keep the raw Chat scanner's flush-before-read contract while allowing its
// consumer to send keepalives or close an idle upstream. All downstream writes
// stay on the consumer goroutine; byte activity is independent of SSE framing.
func (s *OpenAIGatewayService) startRawChatScanner(body io.ReadCloser) (*openAIPassthroughActivityReader, <-chan rawChatScanEvent, func()) {
	activity := newOpenAIPassthroughActivityReader(body)
	events := make(chan rawChatScanEvent, 16)
	done := make(chan struct{})
	finished := make(chan struct{})
	send := func(event rawChatScanEvent) bool {
		select {
		case events <- event:
			return true
		case <-done:
			return false
		}
	}
	go func() {
		defer close(finished)
		defer close(events)
		reader := &flushBeforeUpstreamRead{r: activity, flush: func() {
			ack := make(chan struct{})
			if send(rawChatScanEvent{beforeRead: ack}) {
				select {
				case <-ack:
				case <-done:
				}
			}
		}}
		scanner := s.newUpstreamSSEScanner(reader)
		for scanner.Scan() {
			if !send(rawChatScanEvent{line: scanner.Text()}) {
				return
			}
		}
		if err := scanner.Err(); err != nil {
			send(rawChatScanEvent{err: err})
		}
	}()
	return activity, events, func() {
		close(done)
		_ = body.Close()
		timer := time.NewTimer(openAIStreamScannerShutdownTimeout)
		defer timer.Stop()
		select {
		case <-finished:
		case <-timer.C:
		}
	}
}
