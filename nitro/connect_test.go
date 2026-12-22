package nitro

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"
	"time"
)

func TestConnectRetries(t *testing.T) {
	d, w, p := dial, connectWindow, connectPause
	defer func() { dial, connectWindow, connectPause = d, w, p }()
	connectWindow, connectPause = 200*time.Millisecond, 10*time.Millisecond

	calls, failures := 0, 0
	var fail error
	dial = func(context.Context, string, string) (net.Conn, error) {
		if calls++; calls <= failures {
			return nil, &net.OpError{Op: "dial", Err: fail}
		}
		c, _ := net.Pipe()
		return c, nil
	}

	// A device that answers at the third attempt is reached.
	fail, failures = syscall.EHOSTUNREACH, 2
	if c, err := connect(context.Background(), "x:1"); err != nil || calls != 3 {
		t.Fatalf("after two failures: %v, %d attempts", err, calls)
	} else {
		c.Close()
	}

	// One that never answers is given up.
	var ce *ConnectError
	calls, failures = 0, 1<<30
	if _, err := connect(context.Background(), "x:1"); !errors.As(err, &ce) || calls < 3 {
		t.Errorf("never answers: %v, %d attempts", err, calls)
	}

	// Nothing listens there: no point in insisting.
	calls, fail = 0, syscall.ECONNREFUSED
	if _, err := connect(context.Background(), "x:1"); !errors.As(err, &ce) || calls != 1 {
		t.Errorf("refused: %v, %d attempts", err, calls)
	}

	// Cancel works between attempts.
	calls, fail = 0, syscall.EHOSTUNREACH
	connectWindow, connectPause = time.Hour, time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := connect(ctx, "x:1"); !errors.Is(err, ErrCanceled) {
		t.Errorf("canceled: %v", err)
	}
}
