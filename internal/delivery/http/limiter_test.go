package http

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// A limiter remembers at most maxTrackedIPs addresses: expired ones go first, then arbitrary ones.
func TestLimiterEvicts(t *testing.T) {
	l := newFailLimiter(3, time.Hour)
	ctx := context.Background()
	l.fails["old"] = []time.Time{time.Now().Add(-2 * time.Hour)}
	for i := range maxTrackedIPs + 5 {
		l.fail(ctx, fmt.Sprintf("10.0.%d.%d", i/256, i%256))
	}
	if len(l.fails) > maxTrackedIPs {
		t.Errorf("tracking %d addresses", len(l.fails))
	}
	if _, ok := l.fails["old"]; ok {
		t.Error("the expired entry stayed")
	}
}
