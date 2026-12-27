package main

// The same questions to golang-lru and ristretto as shared.bx and local.bx
// ask. Each line is "cache|what|nanoseconds". Run by ../run.sh.
import (
	"fmt"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/dgraph-io/ristretto/v2"
	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/hashicorp/golang-lru/v2/simplelru"
	"golang.org/x/sync/singleflight"
)

const N = 5_000_000
const SIZE = 10_000

func report(name string, start time.Time, n int) {
	fmt.Printf("%s|%.1f\n", name, float64(time.Since(start).Nanoseconds())/float64(n))
}

var sink int

func main() {
	names := make([]string, 20_000)
	for i := range names {
		names[i] = "product-" + strconv.Itoa(i)
	}
	only := ""
	if len(os.Args) > 1 {
		only = os.Args[1]
	}

	if only == "" || only == "one" {
		s, _ := simplelru.NewLRU[int, int](SIZE, nil)
		c, _ := lru.New[int, int](SIZE)
		e := expirable.NewLRU[int, int](SIZE, nil, time.Minute)
		cs, _ := lru.New[string, string](SIZE)
		for i := 0; i < SIZE; i++ {
			s.Add(i, i)
			c.Add(i, i)
			e.Add(i, i)
			cs.Add(names[i], names[i])
		}
		t := time.Now()
		for i := 0; i < N; i++ {
			v, _ := s.Get(i * 7919 % SIZE)
			sink += v
		}
		report("simplelru|Int hit", t, N)
		t = time.Now()
		for i := 0; i < N; i++ {
			v, _ := c.Get(i * 7919 % SIZE)
			sink += v
		}
		report("golang-lru|Int hit", t, N)
		t = time.Now()
		for i := 0; i < N; i++ {
			v, _ := e.Get(i * 7919 % SIZE)
			sink += v
		}
		report("golang-lru expirable|Int hit", t, N)
		t = time.Now()
		for i := 0; i < N; i++ {
			v, _ := cs.Get(names[i*7919%SIZE])
			sink += len(v)
		}
		report("golang-lru|String hit", t, N)
		t = time.Now()
		for i := 0; i < N; i++ {
			s.Add(SIZE+i, i)
		}
		report("simplelru|Int put", t, N)
		t = time.Now()
		for i := 0; i < N; i++ {
			c.Add(SIZE+i, i)
		}
		report("golang-lru|Int put", t, N)
		t = time.Now()
		for i := 0; i < N; i++ {
			cs.Add(names[i*7919%20_000], "x")
		}
		report("golang-lru|String put", t, N)

		// A missing value computed once: singleflight in front of the cache.
		var g singleflight.Group
		t = time.Now()
		for i := 0; i < N; i++ {
			key := N*2 + i
			if _, ok := c.Get(key); !ok {
				v, _, _ := g.Do(strconv.Itoa(key), func() (any, error) {
					c.Add(key, i)
					return i, nil
				})
				sink += v.(int)
			}
		}
		report("golang-lru|remember, a miss", t, N)

		r, _ := ristretto.NewCache(&ristretto.Config[int, int]{NumCounters: SIZE * 10, MaxCost: SIZE, BufferItems: 64, IgnoreInternalCost: true})
		for i := 0; i < SIZE; i++ {
			r.Set(i, i, 1)
		}
		r.Wait()
		t = time.Now()
		for i := 0; i < N; i++ {
			v, _ := r.Get(i * 7919 % SIZE)
			sink += v
		}
		report("ristretto|Int hit", t, N)
		t = time.Now()
		for i := 0; i < N; i++ {
			r.Set(SIZE+i, i, 1)
		}
		r.Wait()
		report("ristretto|Int put", t, N)
	}

	if only == "" || only == "many" {
		c, _ := lru.New[int, int](SIZE)
		r, _ := ristretto.NewCache(&ristretto.Config[int, int]{NumCounters: SIZE * 10, MaxCost: SIZE, BufferItems: 64, IgnoreInternalCost: true})
		for i := 0; i < SIZE; i++ {
			c.Add(i, i)
			r.Set(i, i, 1)
		}
		r.Wait()
		for _, name := range []string{"golang-lru", "ristretto"} {
			var wg sync.WaitGroup
			t := time.Now()
			for w := 0; w < 8; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					sum := 0
					for i := 0; i < N/8; i++ {
						var v int
						if name == "golang-lru" {
							v, _ = c.Get(i * 7919 % SIZE)
						} else {
							v, _ = r.Get(i * 7919 % SIZE)
						}
						sum += v
					}
					_ = sum
				}()
			}
			wg.Wait()
			report(name+"|Int hit, 8 at once", t, N)
		}
	}
}
