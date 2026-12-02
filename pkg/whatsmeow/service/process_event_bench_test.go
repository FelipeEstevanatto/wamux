package whatsmeow_service

import (
	"strconv"
	"testing"

	"github.com/felipeestevanatto/wamux/pkg/config"
	logger_wrapper "github.com/felipeestevanatto/wamux/pkg/logger"

	"go.mau.fi/whatsmeow/types"
)

// benchHarness is the event harness with its webhook and typebot sinks drained,
// so a benchmark measures processEvent and not a full channel.
func benchHarness(b *testing.B) *eventHarness {
	t := &testing.T{}
	h := newEventHarness(t)
	b.Cleanup(func() {
		// newEventHarness registers cleanups on t; run the important one here.
		_ = h.cli.loggerWrapper.GetLogger(testInstanceID).Close()
	})
	done := make(chan struct{})
	b.Cleanup(func() { close(done) })
	go func() {
		for {
			select {
			case <-h.svc.webhooks:
			case <-h.svc.globals:
			case <-done:
				return
			}
		}
	}()
	return h
}

// BenchmarkProcessEventMessage is one inbound text message: dedupe, persist
// (into a fake repository), payload build and webhook dispatch.
func BenchmarkProcessEventMessage(b *testing.B) {
	h := benchHarness(b)
	t := &testing.T{}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		h.cli.processEvent(inbound(t, "MSG"+strconv.Itoa(i), "hello there"))
	}
}

// BenchmarkProcessEventReceipt is a delivery receipt, the most frequent event.
func BenchmarkProcessEventReceipt(b *testing.B) {
	h := benchHarness(b)
	t := &testing.T{}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		h.cli.processEvent(receipt(t, types.ReceiptTypeDelivered, "MSG"+strconv.Itoa(i)))
	}
}

// BenchmarkProcessEventReceiptUnsubscribed is a receipt for an instance on the
// default subscriptions (MESSAGE, SEND_MESSAGE), which does not deliver it. The
// subscribed variant above is what every receipt used to cost.
func BenchmarkProcessEventReceiptUnsubscribed(b *testing.B) {
	h := benchHarness(b)
	h.cli.Instance.Events = ""
	t := &testing.T{}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		h.cli.processEvent(receipt(t, types.ReceiptTypeDelivered, "MSG"+strconv.Itoa(i)))
	}
}

// The same events with LOG_LEVEL=WARN: the info lines processEvent writes for
// every event are dropped before they are formatted.
func BenchmarkProcessEventQuietLogs(b *testing.B) {
	for _, name := range []string{"message", "receipt"} {
		b.Run(name, func(b *testing.B) {
			h := benchHarness(b)
			quiet := logger_wrapper.NewLoggerManager(&config.Config{LogDirectory: b.TempDir(), LogLevel: "WARN"})
			b.Cleanup(func() { _ = quiet.GetLogger(testInstanceID).Close() })
			h.cli.loggerWrapper = quiet
			t := &testing.T{}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				id := "MSG" + strconv.Itoa(i)
				if name == "message" {
					h.cli.processEvent(inbound(t, id, "hello there"))
				} else {
					h.cli.processEvent(receipt(t, types.ReceiptTypeDelivered, id))
				}
			}
		})
	}
}
