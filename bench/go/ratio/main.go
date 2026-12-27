// How often golang-lru, 2Q, ARC and ristretto have the answer, with 1000 places,
// for the same questions as ratio.bx asks.
package main

import (
	"fmt"

	"github.com/dgraph-io/ristretto/v2"
	"github.com/hashicorp/golang-lru/arc/v2"
	lru "github.com/hashicorp/golang-lru/v2"
)

type rng uint64

func (r *rng) next(n int64) int64 {
	*r = *r*6364136223846793005 + 1442695040888963407
	return int64(uint64(*r)>>33) % n
}

const ASKS = 1_000_000

// 0: some keys are popular. 1: the same, and one ask in three reads a long
// list once. 2: what is popular changes slowly. 3: a loop larger than the cache.
func trace(kind int) []int64 {
	r := rng(7)
	out := make([]int64, ASKS)
	scan := int64(10_000_000)
	for i := range out {
		u := float64(r.next(1<<30)) / float64(1<<30)
		key := int64(u * u * u * u * 100_000)
		switch kind {
		case 1:
			if i/1000%3 == 0 {
				scan++
				key = scan
			}
		case 2:
			key += int64(i / 100)
		case 3:
			key = int64(i % 1500)
		}
		out[i] = key
	}
	return out
}

func main() {
	fmt.Printf("%-14s %8s %8s %8s %8s\n", "", "popular", "scans", "moving", "loop")
	for _, name := range []string{"lru", "2q", "arc", "ristretto"} {
		fmt.Printf("%-14s", name)
		for kind := 0; kind < 4; kind++ {
			var get func(int64) bool
			var put func(int64)
			switch name {
			case "lru":
				c, _ := lru.New[int64, int](1000)
				get = func(k int64) bool { _, ok := c.Get(k); return ok }
				put = func(k int64) { c.Add(k, 1) }
			case "2q":
				c, _ := lru.New2Q[int64, int](1000)
				get = func(k int64) bool { _, ok := c.Get(k); return ok }
				put = func(k int64) { c.Add(k, 1) }
			case "arc":
				c, _ := arc.NewARC[int64, int](1000)
				get = func(k int64) bool { _, ok := c.Get(k); return ok }
				put = func(k int64) { c.Add(k, 1) }
			case "ristretto":
				c, _ := ristretto.NewCache(&ristretto.Config[int64, int]{NumCounters: 10_000, MaxCost: 1000, BufferItems: 64, IgnoreInternalCost: true})
				get = func(k int64) bool { _, ok := c.Get(k); return ok }
				put = func(k int64) { c.Set(k, 1, 1); c.Wait() }
			}
			hits := 0
			for _, k := range trace(kind) {
				if get(k) {
					hits++
				} else {
					put(k)
				}
			}
			fmt.Printf(" %7.1f%%", float64(hits)*100/ASKS)
		}
		fmt.Println()
	}
}
