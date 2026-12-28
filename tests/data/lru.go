// Writes lru.txt: what github.com/hashicorp/golang-lru/v2 (MPL-2.0) answers to
// a million random questions. golden_test.bx asks a cache.Local the same.
//
//	go run lru.go > lru.txt        (after: go mod init x; go get github.com/hashicorp/golang-lru/v2)
package main

import (
	"fmt"

	"github.com/hashicorp/golang-lru/v2/simplelru"
)

type rng uint64

func (r *rng) next(n int64) int64 {
	*r = *r*6364136223846793005 + 1442695040888963407
	return int64(uint64(*r)>>33) % n
}

// FNV-1a over whole numbers.
func add(h, n int64) int64 { return (h ^ n) * 1099511628211 }

func main() {
	fmt.Println("# seed size keys | answers, entries that left, keys at the end")
	for seed := 1; seed <= 40; seed++ {
		r := rng(seed)
		size := 1 + r.next(300)
		keys := size/2 + 1 + r.next(size*3+3)
		var answers, left int64 = 1, 1
		c, _ := simplelru.NewLRU[int64, int64](int(size), func(k, v int64) { left = add(add(left, k), v) })
		for i := int64(0); i < 25_000; i++ {
			key := r.next(keys)
			switch op := r.next(100); {
			case op < 50:
				v, ok := c.Get(key)
				if !ok {
					v = -1
				}
				answers = add(answers, v)
			case op < 90:
				c.Add(key, i)
			case op < 94:
				v, ok := c.Peek(key)
				if !ok {
					v = -2
				}
				answers = add(answers, v)
			case op < 97:
				c.Remove(key)
			case op < 99:
				k, _, ok := c.GetOldest()
				if !ok {
					k = -3
				}
				answers = add(answers, k)
			default:
				if r.next(20) == 0 {
					c.Resize(int(1 + r.next(300)))
				}
			}
			answers = add(answers, int64(c.Len()))
		}
		var end int64 = 1
		for _, k := range c.Keys() {
			end = add(end, k)
		}
		fmt.Println(seed, answers, left, end)
	}
}
