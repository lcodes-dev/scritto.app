package core

import (
	"context"
	"sync"
)

// changeCounter goes up on every change; waiters wake when it passes the number they saw.
type changeCounter struct {
	lock    sync.Mutex
	number  uint32
	changed chan struct{}
}

func newChangeCounter() *changeCounter {
	return &changeCounter{changed: make(chan struct{})}
}

func (counter *changeCounter) current() uint32 {
	counter.lock.Lock()
	defer counter.lock.Unlock()
	return counter.number
}

func (counter *changeCounter) increase() {
	counter.lock.Lock()
	defer counter.lock.Unlock()
	counter.number++
	close(counter.changed)
	counter.changed = make(chan struct{})
}

// waitPast returns the new number once it is above seen, or seen when ctx ends first.
func (counter *changeCounter) waitPast(ctx context.Context, seen uint32) uint32 {
	for {
		counter.lock.Lock()
		number, changed := counter.number, counter.changed
		counter.lock.Unlock()
		if number > seen {
			return number
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return seen
		}
	}
}
