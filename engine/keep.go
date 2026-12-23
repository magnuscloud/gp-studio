package engine

import "sync"

// keep returns load with its first good result remembered. Callers at the
// same time wait for one load. A failure is not remembered (a full disk, for
// example, may pass), so the next call tries again.
func keep[T any](load func() (T, error)) func() (T, error) {
	var mu sync.Mutex
	var done bool
	var kept T
	return func() (T, error) {
		mu.Lock()
		defer mu.Unlock()
		if done {
			return kept, nil
		}
		v, err := load()
		if err == nil {
			kept, done = v, true
		}
		return v, err
	}
}
