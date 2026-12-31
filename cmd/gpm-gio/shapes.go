package main

import (
	"hash/maphash"
	"sync"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// shapeCache keeps the paths between frames. Gio only reuses what it computed
// for a path, which is a lot for a stroke, if the path was not written again.
type shapeCache struct {
	mu    sync.Mutex // a window may open while the last one is closing
	seed  maphash.Seed
	frame int
	m     map[uint64]*shape
}

type shape struct {
	spec clip.PathSpec
	used int // last frame
}

var shapes = shapeCache{seed: maphash.MakeSeed(), m: map[uint64]*shape{}}

func (c *shapeCache) spec(p path, scale float32, off f32.Point) clip.PathSpec {
	var h maphash.Hash
	h.SetSeed(c.seed)
	maphash.WriteComparable(&h, scale)
	maphash.WriteComparable(&h, off)
	for _, s := range p {
		maphash.WriteComparable(&h, s)
	}
	key := h.Sum64()
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.m[key]
	if s == nil {
		s = &shape{spec: spec(new(op.Ops), p, scale, off)}
		c.m[key] = s
	}
	s.used = c.frame
	return s.spec
}

// next starts a frame and forgets what the last ones did not draw.
func (c *shapeCache) next() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.frame++
	for k, s := range c.m {
		if c.frame-s.used > 2 {
			delete(c.m, k)
		}
	}
}

func (c *shapeCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.m)
}
