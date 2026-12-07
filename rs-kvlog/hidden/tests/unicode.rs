use kvlog::record::HEADER_LEN;
use kvlog::{Options, Record, Store};
use std::fs;
use std::path::PathBuf;
use std::sync::atomic::{AtomicUsize, Ordering};

static N: AtomicUsize = AtomicUsize::new(0);

struct TempDir(PathBuf);

impl TempDir {
    fn new(tag: &str) -> TempDir {
        let p = std::env::temp_dir().join(format!("kvlog-uni-{}-{}-{}", std::process::id(), tag, N.fetch_add(1, Ordering::SeqCst)));
        let _ = fs::remove_dir_all(&p);
        TempDir(p)
    }
}

impl Drop for TempDir {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.0);
    }
}

const VALUES: &[(&str, &str)] = &[
    ("city:zurich", "Zürich"),
    ("cafe", "café crème"),
    ("greeting:ja", "こんにちは世界"),
    ("emoji", "deploy 🚀✅ done"),
    ("plain", "ascii only"),
    ("mixed", "naïve façade — résumé"),
    ("ключ", "значение"),
];

fn fill(s: &mut Store) {
    for (k, v) in VALUES {
        s.put(k, v).unwrap();
    }
}

fn check(s: &Store) {
    for (k, v) in VALUES {
        assert_eq!(s.get(k).unwrap().as_deref(), Some(*v), "key {k}");
    }
}

#[test]
fn record_round_trip_non_ascii() {
    for (k, v) in VALUES {
        let r = Record::put(*k, *v);
        let b = r.encode();
        assert_eq!(b.len(), HEADER_LEN + k.len() + v.len());
        let (d, n) = Record::decode(&b).unwrap();
        assert_eq!((d, n), (r, b.len()));
    }
}

#[test]
fn get_in_same_session() {
    let d = TempDir::new("same");
    let mut s = Store::open(&d.0).unwrap();
    fill(&mut s);
    check(&s);
}

#[test]
fn reopen_with_non_ascii_values_in_the_middle() {
    let d = TempDir::new("reopen");
    {
        let mut s = Store::open(&d.0).unwrap();
        s.put("before", "1").unwrap();
        fill(&mut s);
        s.put("after", "2").unwrap();
        s.delete("plain").unwrap();
    }
    let s = Store::open(&d.0).unwrap();
    assert_eq!(s.get("before").unwrap().as_deref(), Some("1"));
    assert_eq!(s.get("after").unwrap().as_deref(), Some("2"));
    assert_eq!(s.get("cafe").unwrap().as_deref(), Some("café crème"));
    assert_eq!(s.get("plain").unwrap(), None);
    assert_eq!(s.stats().truncated_tail_bytes, 0);
}

#[test]
fn compaction_with_non_ascii_values() {
    let d = TempDir::new("compact");
    let mut s = Store::open(&d.0).unwrap();
    fill(&mut s);
    fill(&mut s);
    s.compact().unwrap();
    check(&s);
    let st = s.stats();
    assert_eq!(st.log_bytes, fs::metadata(d.0.join(kvlog::store::LOG_NAME)).unwrap().len());
    assert_eq!(st.log_bytes, st.live_bytes);
    s.put("later", "après").unwrap();
    assert_eq!(s.get("later").unwrap().as_deref(), Some("après"));
}

#[test]
fn compaction_then_reopen() {
    let d = TempDir::new("compact-reopen");
    {
        let mut s = Store::open(&d.0).unwrap();
        fill(&mut s);
        s.compact().unwrap();
        s.put("x", "ünïcödé").unwrap();
    }
    let s = Store::open(&d.0).unwrap();
    check(&s);
    assert_eq!(s.get("x").unwrap().as_deref(), Some("ünïcödé"));
    assert_eq!(s.len(), VALUES.len() + 1);
}

#[test]
fn prefix_scan_and_keys_non_ascii() {
    let d = TempDir::new("scan");
    let mut s = Store::open(&d.0).unwrap();
    fill(&mut s);
    let m = s.scan_prefix("greeting:").unwrap();
    assert_eq!(m.get("greeting:ja").map(String::as_str), Some("こんにちは世界"));
    assert!(s.keys().contains(&"ключ".to_string()));
}

#[test]
fn auto_compaction_with_non_ascii_values() {
    let d = TempDir::new("auto");
    let opts = Options { auto_compact_ratio: 0.5, auto_compact_min_bytes: 4096, ..Options::default() };
    let mut s = Store::open_with(&d.0, opts).unwrap();
    for i in 0..1500 {
        s.put("hot", &format!("état n°{i} – ok")).unwrap();
        s.put("cold", "frío").unwrap();
    }
    assert!(s.stats().compactions > 0);
    assert_eq!(s.get("hot").unwrap().as_deref(), Some("état n°1499 – ok"));
    assert_eq!(s.get("cold").unwrap().as_deref(), Some("frío"));
    drop(s);
    let s = Store::open(&d.0).unwrap();
    assert_eq!(s.get("hot").unwrap().as_deref(), Some("état n°1499 – ok"));
}
