// How often moka has the answer, for the same questions as ratio.bx asks.
fn next(x: &mut u64, n: i64) -> i64 {
    *x = x.wrapping_mul(6364136223846793005).wrapping_add(1442695040888963407);
    ((*x >> 33) as i64) % n
}

fn main() {
    print!("moka  ");
    for kind in 0..4 {
        let c: moka::sync::Cache<i64, i64> = moka::sync::Cache::new(1000);
        let (mut r, mut scan, mut hits) = (7u64, 10_000_000i64, 0);
        for i in 0..1_000_000i64 {
            let u = next(&mut r, 1 << 30) as f64 / (1u64 << 30) as f64;
            let mut key = (u * u * u * u * 100_000.0) as i64;
            if kind == 1 && i / 1000 % 3 == 0 {
                scan += 1;
                key = scan;
            }
            if kind == 2 {
                key += i / 100;
            }
            if kind == 3 {
                key = i % 1500;
            }
            if c.get(&key).is_some() {
                hits += 1;
            } else {
                c.insert(key, 1);
                c.run_pending_tasks();
            }
        }
        print!("  {:.1}%", hits as f64 / 10_000.0);
    }
    println!();
}
