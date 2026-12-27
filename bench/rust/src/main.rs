// The same questions to lru and moka as shared.bx and local.bx ask. Each line is
// "cache|what|nanoseconds". Run by ../../run.sh.
use std::hint::black_box;
use std::num::NonZeroUsize;
use std::time::{Duration, Instant};

const N: usize = 5_000_000;
const SIZE: usize = 10_000;

fn report(name: &str, start: Instant) {
    println!("{}|{:.1}", name, start.elapsed().as_nanos() as f64 / N as f64);
}

fn main() {
    let names: Vec<String> = (0..20_000).map(|i| format!("product-{i}")).collect();
    let only = std::env::args().nth(1).unwrap_or_default();

    if only.is_empty() || only == "one" {
        let cap = NonZeroUsize::new(SIZE).unwrap();
        let mut c: lru::LruCache<i64, i64> = lru::LruCache::new(cap);
        let mut s: lru::LruCache<String, String> = lru::LruCache::new(cap);
        let m: moka::sync::Cache<i64, i64> = moka::sync::Cache::new(SIZE as u64);
        let t2: moka::sync::Cache<i64, i64> =
            moka::sync::Cache::builder().max_capacity(SIZE as u64).time_to_live(Duration::from_secs(60)).build();
        let ms: moka::sync::Cache<String, String> = moka::sync::Cache::new(SIZE as u64);
        for i in 0..SIZE {
            c.put(i as i64, i as i64);
            s.put(names[i].clone(), names[i].clone());
            m.insert(i as i64, i as i64);
            t2.insert(i as i64, i as i64);
            ms.insert(names[i].clone(), names[i].clone());
        }
        m.run_pending_tasks();
        t2.run_pending_tasks();
        ms.run_pending_tasks();
        let mut sum = 0i64;

        let t = Instant::now();
        for i in 0..N {
            sum += *c.get(&((i * 7919 % SIZE) as i64)).unwrap_or(&0);
        }
        report("lru|Int hit", t);
        let t = Instant::now();
        for i in 0..N {
            sum += s.get(&names[i * 7919 % SIZE]).map_or(0, |v| v.clone().len()) as i64;
        }
        report("lru|String hit", t);
        let t = Instant::now();
        for i in 0..N {
            c.put((SIZE + i) as i64, i as i64);
        }
        report("lru|Int put", t);
        let t = Instant::now();
        for i in 0..N {
            s.put(names[i * 7919 % 20_000].clone(), "x".to_string());
        }
        report("lru|String put", t);
        let t = Instant::now();
        for i in 0..N {
            sum += m.get(&((i * 7919 % SIZE) as i64)).unwrap_or(0);
        }
        report("moka|Int hit", t);
        let t = Instant::now();
        for i in 0..N {
            sum += t2.get(&((i * 7919 % SIZE) as i64)).unwrap_or(0);
        }
        report("moka ttl|Int hit", t);
        let t = Instant::now();
        for i in 0..N {
            sum += ms.get(&names[i * 7919 % SIZE]).map_or(0, |v| v.len()) as i64;
        }
        report("moka|String hit", t);
        let t = Instant::now();
        for i in 0..N {
            m.insert((SIZE + i) as i64, i as i64);
        }
        report("moka|Int put", t);
        let t = Instant::now();
        for i in 0..N {
            sum += m.get_with((N * 2 + i) as i64, || i as i64);
        }
        report("moka|remember, a miss", t);
        black_box(sum);
    }

    if only.is_empty() || only == "many" {
        let m: moka::sync::Cache<i64, i64> = moka::sync::Cache::new(SIZE as u64);
        for i in 0..SIZE {
            m.insert(i as i64, i as i64);
        }
        m.run_pending_tasks();
        let t = Instant::now();
        std::thread::scope(|sc| {
            for _ in 0..8 {
                sc.spawn(|| {
                    let mut sum = 0;
                    for i in 0..N / 8 {
                        sum += m.get(&((i * 7919 % SIZE) as i64)).unwrap_or(0);
                    }
                    black_box(sum);
                });
            }
        });
        report("moka|Int hit, 8 at once", t);
    }
}
