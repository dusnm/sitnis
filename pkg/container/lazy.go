package container

import "sync"

// lazy holds a value built once, on first use, by whichever goroutine
// gets there first.
type lazy[T any] struct {
	once sync.Once
	v    T
}

func (l *lazy[T]) get(build func() T) T {
	l.once.Do(func() { l.v = build() })

	return l.v
}
