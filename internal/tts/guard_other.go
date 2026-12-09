//go:build !windows

package tts

import (
	"context"
	"sync"
)

var (
	namedMu    sync.Mutex
	namedLocks = map[string]chan struct{}{}
)

// AcquireGPULock serializes inference using a context-aware lock on non-Windows hosts.
func AcquireGPULock(ctx context.Context, name string) (func(), error) {
	if name == "" {
		name = "SiVoiceInference"
	}
	namedMu.Lock()
	ch, ok := namedLocks[name]
	if !ok {
		ch = make(chan struct{}, 1)
		namedLocks[name] = ch
	}
	namedMu.Unlock()

	select {
	case ch <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() { <-ch })
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
