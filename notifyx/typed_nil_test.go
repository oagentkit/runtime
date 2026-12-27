package notifyx

import (
	"context"
	"testing"
)

type typedNilSink struct{}

func (*typedNilSink) Notify(context.Context, Payload) error { return nil }

func mustPanicSink(t *testing.T, label string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s 必须在构造期 panic（nil/typed-nil sink 放行后会在投递 goroutine panic）", label)
		}
	}()
	f()
}

func TestNewNotifierRejectsNilAndTypedNilSink(t *testing.T) {
	mustPanicSink(t, "nil sink", func() { NewNotifier(nil) })
	var s *typedNilSink
	mustPanicSink(t, "typed-nil sink", func() { NewNotifier(s) })
	var fn SinkFunc
	mustPanicSink(t, "nil SinkFunc", func() { NewNotifier(fn) })
}
