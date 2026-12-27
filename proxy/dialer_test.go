package proxy

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"
)

func TestDialRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		refused := errors.New("connection refused")
		calls := 0
		err := retrySessions(t.Context(), func(context.Context) (bool, error) {
			calls++
			return false, refused
		})
		if !errors.Is(err, refused) || calls != 5 {
			t.Fatalf("initial connection made %d attempts, err %v", calls, err)
		}

		calls = 0
		start := time.Now()
		err = retrySessions(t.Context(), func(context.Context) (bool, error) {
			calls++
			switch calls {
			case 1, 10:
				return true, io.ErrUnexpectedEOF
			case 19:
				return true, io.EOF
			default:
				return false, refused
			}
		})
		if err != nil || calls != 19 || time.Since(start) < 30*time.Second {
			t.Fatalf("reconnect after failures took %v and %d attempts, err %v", time.Since(start), calls, err)
		}
	})
}

func TestCancelRetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(time.Millisecond, cancel)
		start := time.Now()
		err := retrySessions(ctx, func(context.Context) (bool, error) {
			return false, io.EOF // EOF during registration is a failure.
		})
		if err != nil || time.Since(start) != time.Millisecond {
			t.Fatalf("cancel took %v, err %v", time.Since(start), err)
		}
	})
}
