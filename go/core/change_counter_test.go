package core

import (
	"context"
	"testing"
	"time"
)

func TestAWaiterWakesWhenSomethingChanges(t *testing.T) {
	counter := newChangeCounter()
	go func() {
		time.Sleep(10 * time.Millisecond)
		counter.increase()
	}()
	expectEqual(t, counter.waitPast(context.Background(), 0), uint32(1))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	expectEqual(t, counter.waitPast(ctx, 1), uint32(1))
}
