# cache

A program's memory cache, for [BinX](https://binx-lang.org): values that are slow to get, kept for a while, for all the processes of the program. If you know Laravel's `Cache`, you know this one.

```binx
import cache

let prices: cache.Cache[String, Int] = cache.new(10_000)      // at most 10,000 entries

let p = prices.remember("latte", 60_000, fn() => load_price("latte"))   // kept for a minute
prices.put("latte", 525, 60_000)
prices.get("latte")                                           // Int?
prices.forget("latte")
prices.flush()
```

- **Computed once.** When 100 processes ask for the same missing value, one computes it and 99 wait for the answer. A failure goes to all of them and isn't kept.
- **Never too big.** At most so many entries, or so much weight. The least recently used leaves first, or the least often used, or the oldest.
- **Time to live, time to idle**, for the whole cache or for one entry. An old value can be given while a new one is computed.
- **Tags, counters, locks, statistics**, and a function that's told what left and why.
- **Two kinds.** `Cache` is shared by all processes. `Local` belongs to one process.
- **Other places.** The same code can keep its entries in Redis, in files or in a database.

Times are in milliseconds everywhere: `60_000` is a minute.

## Installing

```sh
binx add github.com/binx-packages/cache
```

It needs a BinX whose `shared.Table` has `limit` and `claim`.

## Contents

- [Making a cache](#making-a-cache)
- [Reading and writing](#reading-and-writing)
- [Remembering](#remembering)
- [An old value while a new one is computed](#an-old-value-while-a-new-one-is-computed)
- [Changing a value](#changing-a-value)
- [Tags](#tags)
- [Locks](#locks)
- [Times, weights and policies](#times-weights-and-policies)
- [When an entry leaves](#when-an-entry-leaves)
- [Statistics](#statistics)
- [Local: a cache for one process](#local-a-cache-for-one-process)
- [Another place for the entries](#another-place-for-the-entries)
- [All the settings](#all-the-settings)
- [How it works, and what a question costs](#how-it-works-and-what-a-question-costs)
- [Compared with Go, Rust and Laravel](#compared-with-go-rust-and-laravel)
- [Limits](#limits)
- [Tests](#tests)

## Making a cache

Make it once, when the program starts, and pass it around. A copy leads to the same entries.

| Function | Gives a cache |
|---|---|
| `cache.new(entries)` | Of at most so many entries (`0`: no limit) |
| `cache.with(settings)` | With [settings](#all-the-settings) |
| `cache.weighing(settings, weigh)` | Whose entries [weigh](#weight) what `weigh(key, value)` says |
| `cache.named(name, settings)` | With a name: every place in the program that says this name gets the same cache |
| `cache.on(store)`, `cache.on_with`, `cache.on_using` | Whose entries are [somewhere else](#another-place-for-the-entries) |
| `cache.local(entries)`, `cache.local_with(settings)` | [For one process](#local-a-cache-for-one-process) |

Write the type where you keep it: `let prices: cache.Cache[String, Int] = ...`. A key is anything a `Map` takes as a key. A value is anything but a connection or an open file: those belong to one process.

`close()` ends a cache and frees its entries. A process that uses it after that is stopped.

```binx
// Anywhere in the program, without passing it around:
let prices: cache.Cache[String, Int] = cache.named("prices", cache.Settings(ttl: 60_000))
```

Give one name one type of key and value.

## Reading and writing

| Method | What it does |
|---|---|
| `get(key) -> V?` | The value, or `none` |
| `has(key) -> Bool` | Whether it's there |
| `peek(key) -> V?` | As `get`, but it doesn't count as a use: the entry leaves no later for it |
| `many(keys) -> Map[K, V]` | The values that are there |
| `pull(key) -> V?` | The value, and forgets it. Only one process gets it |
| `put(key, value, ms)` | Keeps it for `ms`. With `0` or less the key is forgotten, as in Laravel |
| `set(key, value)` | Keeps it for the cache's own time (`Settings.ttl`) |
| `forever(key, value)` | Keeps it without an end. It still leaves when its room is needed |
| `put_many(values, ms)` | A `Map` of them |
| `put_with(key, value, keep)` | With [its own times, weight and tags](#what-one-entry-can-say) |
| `add(key, value, ms) -> Bool` | Only when the key isn't there. Of many processes, one gets `true` |
| `touch(key, ms) -> Bool` | Its time starts again, `ms` from now. Its time to idle is then the cache's own (`Settings.idle`) |
| `forget(key) -> Bool` | `false` when it wasn't there |
| `forget_if(test) -> Int` | Every entry for which `test(key, value)` is true; gives how many |
| `flush()` | Forgets everything |
| `len()`, `keys()`, `entries()` | What is in memory, the next to leave first ([nearly](#who-leaves-nearly-in-order)). An entry has `key`, `value` and `version` |
| `next_out() -> K?` | The key that would leave next |
| `expires_in(key) -> Int?` | The milliseconds it has left; `-1` without an end; `none` when it isn't there |
| `resize(entries, weight)` | Other limits, while it runs |

```binx
prices.put_many({"latte": 525, "mocha": 600}, 60_000)
prices.many(["latte", "tea"])                      // {"latte": 525}
prices.forget_if(fn(item, cents) => cents > 550)   // 1
```

What one process wrote, it reads back, and what it forgot is gone when `forget` returns.

## Remembering

```binx
let cents = prices.remember("latte", 60_000, fn() => load_price("latte"))
```

The value if it's there. If not, `load_price` runs, and its answer is kept for a minute.

| Method | |
|---|---|
| `remember(key, ms, make) -> V!` | Kept for `ms` |
| `remember_forever(key, make) -> V!` | Without an end |
| `flexible(key, fresh, ms, make) -> V!` | [An old value while a new one is computed](#an-old-value-while-a-new-one-is-computed) |
| `remember_with(key, keep, make) -> V!` | With [its own times, weight and tags](#what-one-entry-can-say) |

When many processes ask for the same missing key together:

- **One computes, the others wait** for its value. Go calls this singleflight.
- **It fails:** all who wait get the same failure, and nothing is kept. The next question computes again.
- **It crashes, or is stopped:** the next one who waits computes. Nobody waits for a process that is gone.
- **The key is forgotten or put meanwhile**, or its tag is forgotten, or the cache is flushed: they still get the value, but it isn't kept. It may be from before the change.
- **It takes too long:** with `Settings(patience: 2_000)` a process waits at most 2 seconds for another's computation, then it computes for itself. Without it, it waits as long as needed. After `Settings.longest`, an hour, a computation is given up: the next question starts another one.

The function runs in the process that asks, so its failures and its crash are yours, not the cache's.

## An old value while a new one is computed

```binx
let menu = menus.flexible("today", 60_000, 3_600_000, fn() => load_menu())
```

For a minute the value is new. After that and until an hour, the old value is given at once, and one process computes the new one behind. Nobody waits, except for the very first value. This is Laravel's `Cache::flexible`, and what other caches call refresh ahead.

When the new one fails, the old one stays, and `Settings.failed` is told.

## Changing a value

```binx
let visits: cache.Cache[String, Int] = cache.new(1_000)
cache.increment(visits, "home", 1)    // 1
cache.increment(visits, "home", 5)    // 6
cache.decrement(visits, "home", 2)    // 4
```

A missing number starts at 0. However many processes count together, no count is lost. A number stops at the largest and the smallest `Int`. These two are functions of the package, because they only make sense for a cache of `Int`.

`update(key, change) -> V?` changes any value. `change` gets the value or `none`, and gives the new one, or `none` to forget it:

```binx
let carts: cache.Cache[Int, List[String]] = cache.new(1_000)
carts.update(7, fn(was) -> List[String]? {
  var lines = was ?? []
  lines.push("latte")
  lines
})
```

When another process changed the value meanwhile, `change` is called again with the newer one. So it may run more than once: let it calculate, nothing else. The entry keeps its time and its tags.

## Tags

```binx
let cafe = prices.tags(["cafe", "hot"])
cafe.put("latte", 525, 60_000)
let mocha = cafe.remember("mocha", 60_000, fn() => load_price("mocha"))

prices.get("latte")          // 525: found with or without its tags
prices.forget_tag("hot")     // every entry with this tag
cafe.flush()                 // every entry with one of the two
```

`tags(names)` gives the same cache, with `get`, `put`, `set`, `forever`, `remember` and `flush`. In Laravel you need the tags to read an entry again; here the key is enough, so one key has one value.

## Locks

```binx
let lock = prices.lock("report", 10_000)
if lock.get() {
  write_report()
  lock.release()
}
```

The lock opens by itself after 10 seconds, in case its owner can't do it any more (`0`: never).

| Method | What it does |
|---|---|
| `get() -> Bool` | `true` when it was free, and is now yours |
| `wait(ms) -> Bool` | Waits at most `ms` for it. Who waits first gets it first |
| `run(ms, work) -> T!` | Waits, does `work`, and releases it, also when `work` fails. `Unavailable` when it didn't come in time |
| `renew(ms) -> Bool` | Its time starts again. `false` when it isn't yours any more |
| `release() -> Bool` | `false` when it wasn't yours |
| `force_release() -> Bool` | Opens it, whoever has it |

```binx
prices.lock("report", 10_000).run(5_000, write_report)?
```

Each `prices.lock(...)` is another owner. A lock can be given to another process, which may release it.

A lock is for the processes of one program, also when the entries are in a store. If `work` crashes, `run` can't release the lock, and it opens when its time is over.

## Times, weights and policies

### Times

```binx
let sessions: cache.Cache[String, String] = cache.with(cache.Settings(
  ttl: 3_600_000,    // an entry leaves an hour after it was put
  idle: 900_000      // or when nobody asked for it for 15 minutes
))
sessions.set("s1", "Gilles")            // these times
sessions.put("s2", "Manon", 60_000)     // a minute
sessions.forever("s3", "Luc")           // no hour; the 15 minutes still count
```

An entry whose time is over is never given. Its memory is freed about one `Settings.sweep` later (a second), also when nobody asks. In a cache so big that looking through it takes longer than 10 ms, less often: a hundredth of the time goes to it at most.

### Weight

When entries have very different sizes, limit what they weigh together:

```binx
let photos: cache.Cache[String, Bytes] = cache.weighing(
  cache.Settings(entries: 0, weight: 50_000_000),
  fn(name: String, photo: Bytes) => photo.len()
)
```

At most 50 MB of photos, however many they are. An entry can also say its own weight (`cache.Keep(weight: 300)`). One that says nothing weighs 1. An entry heavier than the whole limit isn't kept. `entries` counts as well: `0` turns that limit off.

### Policies

Who leaves when the cache is full:

| `Settings.policy` | Who leaves | Good for |
|---|---|---|
| `cache.Lru` | An entry not asked for since long ([nearly the longest](#who-leaves-nearly-in-order)) | Most programs. The fastest, with `Fifo` |
| `cache.Lfu` | The entry asked for the least | Some keys are popular and the rest is asked for once |
| `cache.Fifo` | The entry that came first | When a hit must change nothing |

`Lfu` is W-TinyLFU, as in moka and Caffeine: a small window for newcomers, a sketch that counts how often each key was asked for, and a newcomer gets a place only when it's more popular than the entry that would leave for it. All counts are halved from time to time, so old fame fades. `Settings.window`, `shielded` and `sample` tune it.

How often each has the answer, with 1,000 places and a million questions ([`bench/ratio.bx`](bench/ratio.bx)). `Local` keeps the exact order, `Cache` nearly:

| | Some keys are popular | The same, and a long list read once | What is popular changes | A loop over 1,500 keys |
|---|---|---|---|---|
| `Local`, `cache.Lru` | 19.2% | 11.0% | 18.7% | 0.0% |
| `Local`, `cache.Lfu` | 29.0% | 19.0% | 23.4% | 53% to 58% |
| `Local`, `cache.Fifo` | 17.3% | 10.4% | 17.0% | 0.0% |
| `Cache`, `cache.Lru` | 20.0% | 11.5% | 19.3% | 0.0% |
| `Cache`, `cache.Lfu` | 29.5% | 19.3% | 23.0% | 65% |
| `Cache`, `cache.Fifo` | 17.3% | 10.4% | 17.0% | 0.0% |
| moka | 26.5% | 16.2% | 23.6% | 66.5% |
| ristretto | 24.3% | 13.8% | 22.0% | 59.0% |
| golang-lru 2Q | 27.6% | 18.4% | 24.6% | 44.3% |
| golang-lru ARC | 28.8% | 19.4% | 25.9% | 0.1% |

### What one entry can say

```binx
prices.put_with("latte", 525, cache.Keep(ttl: 60_000, idle: 10_000, tags: ["cafe"]))
```

| `Keep` | Default | Meaning |
|---|---|---|
| `ttl` | `0` | Its time. `0`: the cache's own. `cache.FOREVER`: no end |
| `idle` | `0` | It leaves when nobody asked for so long. `0`: the cache's own |
| `fresh` | `0` | Older than this, `remember` still gives it, and computes it again behind |
| `weight` | `0` | How much it weighs. `0`: what the weighing function says, or 1 |
| `tags` | `[]` | Its tags |

## When an entry leaves

```binx
prices.on_leave(fn(item, cents, why) => print("{item} left: {why}"))
```

`why` is `cache.Expired`, `cache.Evicted` (the cache was full), `cache.Replaced` (another value came) or `cache.Forgotten`.

The function runs in a process of its own, one entry after the other. It may be slow, and it may use the cache. When it crashes, it goes on with the next entry. It can be called more than once: each function is told.

If it's slower than the entries that leave, they wait in memory for it.

## Statistics

```binx
let s = prices.stats()
print("{s.hits} hits, {s.misses} misses: {s.hit_ratio()}")
```

| `Stats` | |
|---|---|
| `hits`, `misses`, `hit_ratio()` | Questions that found something, or not; the part that did, from 0.0 to 1.0 |
| `puts` | Values written |
| `evicted`, `expired` | Entries that left because the cache was full, or their time was over |
| `loads`, `load_failures` | Computations of `remember` that gave a value, or failed |
| `load_ms`, `average_load()` | Their time together, and the time of one |
| `shared` | Answers that came from a computation by another process |
| `entries`, `weight` | Now |

`reset_stats()` starts again from 0.

## Local: a cache for one process

When one process needs the values and nobody else, a `Local` is a plain value, without a keeper and without messages:

```binx
var seen: cache.Local[String, Int] = cache.local(1_000)
seen.put("latte", 525, 60_000)

seen.find("latte")
print(seen.found ?? 0)       // 525
```

In BinX, a function that changes a value can't also give one back. A hit changes the order of the entries, so `find` leaves the answer in `found`.

It has the same policies, times, weights and tags:

| Method | |
|---|---|
| `find(key)`, `take(key)`, `remember(key, ms, make)` | The answer is in `found`. `make` here is a function that can't fail |
| `peek(key)`, `has(key)`, `expires_in(key)`, `next_out()`, `entries()`, `len()`, `weight()`, `stats()` | Give their answer directly |
| `put`, `set`, `forever`, `put_with`, `touch`, `forget`, `forget_tag`, `flush`, `resize`, `reset_stats` | As above |
| `on_leave(tell)`, `weigh_by(weigh)` | One function each, called right there |
| `sweep()` | Frees expired entries. Writing does it by itself, once per `Settings.sweep` |

A copy of a `Local` is another cache.

## Another place for the entries

A store keeps text under a key. Four functions make one:

```binx
interface Store {
  fn get(self, key: String) -> String?!
  fn put(self, key: String, text: String, ms: Int) -> !    // ms 0: without an end
  fn forget(self, key: String) -> Bool!                    // false when it wasn't there
  fn flush(self) -> !

  // There already. Write your own when the place can do it in one step.
  fn add(self, key: String, text: String, ms: Int) -> Bool!
  fn increment(self, key: String, by: Int, ms: Int) -> Int!
  fn many(self, keys: List[String]) -> Map[String, String]!
}
```

With the [redis](https://github.com/binx-packages/redis) package:

```binx
import cache
import redis

type InRedis implements cache.Store {
  db: redis.Conn

  fn get(self, key: String) -> String?! {
    self.db.get(key)
  }

  fn put(self, key: String, text: String, ms: Int) -> ! {
    if ms == 0 {
      self.db.set(key, text)
    } else {
      self.db.set_for(key, text, ms)
    }
  }

  fn forget(self, key: String) -> Bool! {
    self.db.delete([key]) > 0
  }

  // The whole Redis database: give the cache one of its own.
  fn flush(self) -> ! {
    self.db.flushdb()
  }

  // In one step, also when other programs do the same.
  fn add(self, key: String, text: String, ms: Int) -> Bool! {
    self.db.set_new(key, text, ms == 0 ? 31_536_000_000 : ms)
  }

  fn increment(self, key: String, by: Int, ms: Int) -> Int! {
    let n = self.db.incr(key, by)
    if ms > 0 and n == by { // a new number: its time starts
      let _ = self.db.expire(key, ms)
    }
    n
  }
}

fn main() -> ! {
  let store = InRedis(redis.pool("redis://localhost:6379/1", 8))
  let prices: cache.Cache[String, Int] = cache.on_with(store, cache.Settings(prefix: "shop."))
  prices.put("latte", 525, 60_000)
  print(prices.get("latte") ?? 0)       // 525
}
```

[`examples/files.bx`](examples/files.bx) keeps entries in files, and [`tests/store_test.bx`](tests/store_test.bx) in a SQLite table.

`get`, `has`, `peek`, `many`, `pull`, `put`, `set`, `forever`, `put_many`, `put_with`, `add`, `touch`, `forget`, `flush`, `remember` and its family, `update`, `increment` and tags all work on a store. What is different there:

- **Values are JSON.** For something JSON doesn't have, like `Bytes`, or to encrypt, give your own two functions: `cache.on_using(store, settings, write, read)`. A field marked `#[Sensitive]` is written as `[hidden]`: use `on_using` for those types too.
- **A store that fails is an empty cache.** The program goes on, slower. `Settings.failed` is told: `cache.Settings(failed: fn(e) => print(e.message))`.
- **One at a time means in this program.** `remember`, `update`, `pull` and `lock` don't know about other programs on the same store. `add` and `increment` do, when the store does them in one step, as above.
- **`update` starts the entry's time again**, with `Settings.ttl`, and its tags are gone.
- **`near` keeps a copy in memory**: `Settings(near: 1_000)` answers from memory for a second before it asks the store again. What another program changes is seen up to a second later.
- **The store decides who leaves.** `idle`, weights and policies are for what is in memory (`near`). So are `len`, `keys`, `entries`, `expires_in`, `forget_if`, `resize` and `on_leave`.

## All the settings

`cache.Settings(entries: 50_000, ttl: 60_000, policy: cache.Lfu)`

| Setting | Default | Meaning |
|---|---|---|
| `entries` | `10_000` | At most so many. `0`: no limit |
| `weight` | `0` | At most so much weight. `0`: no limit |
| `ttl` | `0` | An entry's time when it says none. `0`: no end |
| `idle` | `0` | An entry leaves when nobody asked for so long. `0`: never |
| `policy` | `cache.Lru` | `cache.Lru`, `cache.Lfu` or `cache.Fifo` |
| `window` | `1` | Lfu: percent of the room for newcomers |
| `shielded` | `80` | Lfu: percent of the rest for entries asked for twice |
| `sample` | `10` | Lfu: counts per entry before all are halved |
| `sweep` | `1_000` | Looks for expired entries this often |
| `patience` | `0` | `remember` waits so long for another's computation, then computes for itself. `0`: no limit |
| `longest` | `3_600_000` | After so long, a second process may compute the same value |
| `wait` | `5_000` | No answer from the keeper for so long: it goes on without |
| `inbox` | `0` | So many messages may wait for the keeper; who sends more waits. With `Lfu`, weights or `memory` each write is a message, and the cache may hold so many entries more than its limit, for a moment. `0`: a hundredth of `entries`, from 1 to 1,000 |
| `chances` | `100` | When room is needed, so many entries that were read may be passed over before one leaves. `0` with `cache.Lru` is `cache.Fifo` |
| `urgent` | `false` | The keeper goes before other processes. For a program whose processors are all busy |
| `memory` | `""` | At most so much memory for keys and values, like `"512 MB"` (`KB`, `MB` or `GB`). Entries leave until it fits |
| `near` | `0` | With a store: entries also stay in memory for so long |
| `prefix` | `""` | With a store: written before every key |
| `failed` | `none` | Told when the store fails, or a computation behind |

A setting that makes no sense becomes the nearest that does.

## How it works, and what a question costs

The values are in a [`shared.Table`](https://binx-lang.org/docs/stdlib.html), which every process reads without a message. `get`, `has`, `peek` and `many` look there and ask nobody.

A `put` in a cache with `Lru` or `Fifo`, and without weights, asks nobody either: the table keeps to its limit by itself, and lets an entry go for the one that comes.

One process, the keeper, does the rest. It frees entries whose time is over, knows the tags and the locks, and tells the functions of `on_leave`. `forget`, `pull`, `flush` and `forget_tag` are done by it, and wait for it. With `Lfu`, a limit on weight, or `Settings.memory`, the keeper also decides who leaves: then every write tells it, and costs more.

`remember` that finds nothing claims the key in the table, computes, and puts the value over its claim. A process that finds the claim asks the keeper to wait with it. A `put`, `forget` or `flush` meanwhile ends the claim, so an older value is never kept. With tags, the keeper gives the turn from the start, because it knows when a tag is forgotten.

Each write has a number that never comes back. When two processes write one key at once, their messages may reach the keeper in the other order. So the keeper looks which number the table has, and never takes out a value that's newer than the one it knows. When a process is stopped after it wrote and before it told, the keeper notices that the counts don't fit, looks for the entry it doesn't know, and takes it out.

### Who leaves: nearly in order

A read moves nothing, it's only counted in the entry. When room is needed, the entry whose turn it is goes to the end of the line if it was read since the last time, and the next one is looked at (`Lru`), or its reads are counted first (`Lfu`). So an entry that's in use stays, but two that were both read since are not told apart by which came last. The [table above](#policies) shows what that changes.

With more than 4,096 places, `Lru` and `Fifo` keep a line for each of the table's 64 parts, and the one that leaves is the first of the part the new key goes to. So processes that write don't wait for each other, and `keys()` is in order within each part only.

`Local` keeps the exact order.

### What it costs

Nanoseconds for one operation, less is better. The caches have 10,000 places, and are full. "A value comes" means that another one leaves for it.

| Shared by all processes | `Cache` | golang-lru | ristretto (Go) | moka (Rust) |
|---|---|---|---|---|
| A hit, `Int` | 34 | 24 | 42 | 83 |
| A hit, 8 processes at once | 26 | 153 | 17 | 92 |
| A hit, with `many`, 100 keys | 38 | | | |
| A value comes, `Int` | 81 | 118 | 80 | 438 |
| A value comes, with a time | 118 | | | |
| A value comes, `Lfu` | 783 | | 80 | 438 |
| `remember`, nothing there | 491 | 269 with singleflight | | 980 |
| `remember` with a tag, nothing there | 3,008 | | | |

| For one process | `Local` | `Local`, times | `Local`, Lfu | simplelru (Go) | golang-lru | golang-lru expirable, times | lru (Rust) |
|---|---|---|---|---|---|---|---|
| A hit, `Int` | 33 | 103 | 133 | 16 | 24 | 53 | 6 |
| A hit, `String` | 41 | 110 | 150 | | 34 | | 14 |
| A value comes, `Int` | 163 | 208 | 352 | 110 | 118 | | 30 |
| A value comes, `String` | 213 | 260 | 316 | | 146 | | 66 |

Measured on an Apple M1 with 8 cores, Go 1.26, golang-lru 2.0.7, ristretto 2.4.2, lru 0.12 and moka 0.12: three runs, taking turns, the best of each, with a load average of 4 or less. `binx build --unchecked` changes almost nothing (a shared hit 33 and 34, a value that comes 79 and 81, `remember` 490 and 491). ristretto and moka stand beside `Lfu` too, because that is their policy. With 8 at once it's the time of all divided by all the questions. ristretto's put is only noted: it may drop a value when it's busy.

- **A shared hit takes 34 ns**, between golang-lru and ristretto. With 8 processes at once only ristretto is faster: readers wait for each other only when their keys are in the same of 64 parts.
- **A value that comes and pushes another one out takes 81 ns**, as in ristretto, and less than in golang-lru. An `Int` key with a plain value (`Int`, `Float`, `Bool`) is written over the entry that left; other values are copied, and cost more.
- **`remember` with nothing there takes 0.5 µs** plus the computation, half of moka's time and almost twice singleflight's. When the value is there, it's a hit.
- **What the keeper decides is slow.** A write with `Lfu`, weights or `memory` takes 0.8 µs, more than moka and ten times ristretto: the keeper gets a message, asks the table who was read, and takes one out. A `remember` with tags asks it twice, and takes 3 µs.
- **`Local` is no faster than a full `Cache` for plain numbers.** What it gives is the exact order, `Lfu` at less than half the price, and an answer that no other process can change. The `lru` crate is faster than both.

`bench/run.sh` repeats all of this.

## Compared with Go, Rust and Laravel

| | cache | moka | lru (Rust) | golang-lru | ristretto | Laravel |
|---|---|---|---|---|---|---|
| Least recently used | yes | yes | yes | yes | no | no |
| Least frequently used | W-TinyLFU | W-TinyLFU | no | no (2Q, ARC) | TinyLFU | no |
| First in, first out | yes | no | no | no | no | no |
| Limit by weight | yes | yes | no | no | yes | no |
| Time to live, per cache / per entry | yes / yes | yes / yes | no | yes / no | no / yes | no / yes |
| Time to idle, per cache / per entry | yes / yes | yes / yes | no | no | no | no |
| Told when an entry leaves, and why | yes | yes | no | without why | without why | no |
| Computed once for all who ask | yes | yes | no | with singleflight | no | with a lock |
| Old value while a new one is computed | yes | no | no | no | no | yes |
| Peek, oldest, resize, order | yes | no | yes | yes | no | no |
| Change a value in place | yes | yes | yes | no | no | numbers |
| Forget by a test | yes | yes | no | no | no | no |
| Tags | yes | no | no | no | no | yes |
| Locks | yes | no | no | no | no | yes |
| Statistics | yes | no | no | no | yes | no |
| Entries somewhere else | yes | no | no | no | no | yes |

If you come from there:

| There | Here |
|---|---|
| `Cache::remember`, `rememberForever`, `flexible`, `pull`, `add`, `forever`, `many` | The same names (`remember_forever`) |
| `Cache::lock(...)->block(5, fn)` | `lock.run(5_000, work)` |
| `Cache::memo()` | `Settings.near` |
| moka `get_with`, `try_get_with` | `remember` |
| moka `and_compute_with`, `and_upsert_with` | `update` |
| moka `invalidate_entries_if` | `forget_if` |
| moka `run_pending_tasks`, ristretto `Wait` | Not needed: what you wrote is there for your next question |
| golang-lru `ContainsOrAdd`, `GetOldest`, `Purge` | `add`, `next_out`, `flush` |
| `lru` `pop_lru` | `pull` of `next_out` |
| singleflight `Do`, `Forget` | `remember`, `forget` |

## Limits

- **A `remember` inside itself waits for ever.** When the function of `remember("a", ...)` asks the same cache to remember `"a"`, it waits for its own answer. `Settings.patience` ends such a wait.
- **No 2Q and no ARC**, which golang-lru has. `Lfu` is made for the same problem, a long list read once that pushes out what is popular. In the four tests above it had more hits than 2Q in three, and more than ARC in two; ARC was better where popularity moves (25.9% to 23.4%).
- **A little over its limit, for a moment.** With `Lru` and `Fifo`, by the processes that write right now: one entry each. (`len()` counts the parts of the table one after the other, so while others write it may say more.) With `Lfu` or weights, by `Settings.inbox` entries.
- **`flexible` and a value that came and went.** While the new value is computed behind, another process may `put` one. That one stays. But if it has left again before the computation ends (the cache was full, or its time was over), the computed value is kept, and it may be from before that `put`. Not so with `Lfu` or weights.
- **A process stopped while it computes** leaves its claim in the table, a few hundred bytes, until somebody asks for that key, or writes near it once `Settings.longest` is over.
- **The order of who leaves is nearly exact** in a `Cache`, exact in a `Local`: [how it works](#who-leaves-nearly-in-order).
- **`forget_if` looks at the entries that are there now.** moka's `invalidate_entries_if` returns at once and works behind. Ours copies all entries to the process that asks, so it's slow for a very large cache. Tags are faster.
- **No `demote`** (`lru`): an entry can't be sent to the front of those that leave. `forget` it.
- **No reference to a value inside the cache** (`lru`'s `get_mut`, `iter_mut`): BinX has none. `update` changes a value.
- **No hash function of your own**, and no size reserved at the start: a BinX `Map` has neither setting.
- **No histogram of how long entries lived** (ristretto). `on_leave` tells you about each one.
- **No channel that gives the answer later** (singleflight's `DoChan`): start a process that calls `remember`.
- **One program.** groupcache divides its entries over many computers. This package doesn't: use a store that all of them reach.
- **Memory.** `entries` and `weight` count what you say, not bytes. `Settings.memory` counts the keys and values with what the table needs around them, not the keeper's own lists, which `Lfu`, weights and tags need.

## Tests

`./test.sh` runs 128 tests, and every line of the package must run. Among them:

- A `Local` and golang-lru get the same million random questions, and must give the same answers, entry by entry: what is found, what leaves, and in which order. ([`tests/golden_test.bx`](tests/golden_test.bx))
- Random operations with every policy, with times, weights and tags, and a check of every list inside the cache.
- Processes that write, forget, pull and flush the same keys at once, whose messages come in another order, or never, because the process was stopped. ([`tests/table_test.bx`](tests/table_test.bx))
- 100 processes that ask together for one value; computations that fail, crash, are stopped, take very long, or are forgotten meanwhile.

`binx test --seeds 200` runs the processes in 200 other orders, with a clock that doesn't make anyone wait. `binx test --sanitize owner` checks that no process touches a value of another.

`examples/` has two programs: [`montreal.bx`](examples/montreal.bx), a tour, and [`files.bx`](examples/files.bx).

## License

[Apache License 2.0](LICENSE). See [CONTRIBUTING.md](CONTRIBUTING.md) to help.
