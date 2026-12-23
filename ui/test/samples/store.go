// Package store 存东西
package store

import (
	"errors"
	"fmt"
	stdsync "sync"
)

const maxItems = 100

var ErrFull = errors.New("满了")

type Item struct {
	ID   int64 `json:"id"`
	Name string
	Tags []string
}

type Finder interface {
	Find(id int64) (*Item, error)
}

type Store[T any] struct {
	mu    stdsync.Mutex
	items map[int64]T
}

/* 加一个 */
func (s *Store[T]) Add(id int64, item T) (err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.items) >= maxItems {
		return ErrFull
	}
	s.items[id] = item
	return nil
}

func Names(items ...Item) []string {
	out := make([]string, 0, len(items))
	for i, it := range items {
		switch {
		case it.ID == 0, it.Name == "":
			continue
		default:
			out = append(out, fmt.Sprintf("%d\t%s", i, it.Name))
		}
	}
	go func() { ch := make(chan rune, 1); ch <- 'x' }()
	return out
}
