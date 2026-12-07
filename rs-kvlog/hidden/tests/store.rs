use kvlog::store::LOG_NAME;
use kvlog::{Error, Options, Store};
use std::fs::{self, OpenOptions};
use std::io::Write;
use std::path::PathBuf;
use std::sync::atomic::{AtomicUsize, Ordering};

static N: AtomicUsize = AtomicUsize::new(0);

/// A fresh directory under the system temp dir, removed on drop.
struct TempDir(PathBuf);

impl TempDir {
    fn new(tag: &str) -> TempDir {
        let p = std::env::temp_dir().join(format!("kvlog-test-{}-{}-{}", std::process::id(), tag, N.fetch_add(1, Ordering::SeqCst)));
        let _ = fs::remove_dir_all(&p);
        TempDir(p)
    }
}

impl Drop for TempDir {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.0);
    }
}

#[test]
fn put_get_overwrite_delete() {
    let d = TempDir::new("basic");
    let mut s = Store::open(&d.0).unwrap();
    assert!(s.is_empty());
    s.put("user:1", "alice").unwrap();
    s.put("user:2", "bob").unwrap();
    s.put("user:1", "alice v2").unwrap();
    assert_eq!(s.get("user:1").unwrap().as_deref(), Some("alice v2"));
    assert_eq!(s.get("nope").unwrap(), None);
    assert!(s.delete("user:2").unwrap());
    assert!(!s.delete("user:2").unwrap());
    assert_eq!(s.keys(), vec!["user:1".to_string()]);
    assert_eq!(s.len(), 1);
}

#[test]
fn reopen_rebuilds_index() {
    let d = TempDir::new("reopen");
    {
        let mut s = Store::open(&d.0).unwrap();
        for i in 0..200 {
            s.put(&format!("k{i:03}"), &format!("value number {i}")).unwrap();
        }
        for i in (0..200).step_by(3) {
            s.delete(&format!("k{i:03}")).unwrap();
        }
        s.put("k001", "rewritten").unwrap();
    }
    let s = Store::open(&d.0).unwrap();
    assert_eq!(s.len(), 200 - 67);
    assert_eq!(s.get("k001").unwrap().as_deref(), Some("rewritten"));
    assert_eq!(s.get("k002").unwrap().as_deref(), Some("value number 2"));
    assert_eq!(s.get("k003").unwrap(), None);
}

#[test]
fn compaction_keeps_live_data_and_shrinks() {
    let d = TempDir::new("compact");
    let mut s = Store::open(&d.0).unwrap();
    for round in 0..5 {
        for i in 0..50 {
            s.put(&format!("key-{i}"), &format!("round {round} value {i}")).unwrap();
        }
    }
    s.delete("key-7").unwrap();
    let before = s.stats().log_bytes;
    s.compact().unwrap();
    let st = s.stats();
    assert!(st.log_bytes < before / 4, "{} vs {}", st.log_bytes, before);
    assert_eq!(st.log_bytes, st.live_bytes);
    assert_eq!(st.compactions, 1);
    assert_eq!(s.get("key-3").unwrap().as_deref(), Some("round 4 value 3"));
    assert_eq!(s.get("key-7").unwrap(), None);
    s.put("after", "compaction").unwrap();
    drop(s);
    let s = Store::open(&d.0).unwrap();
    assert_eq!(s.len(), 50);
    assert_eq!(s.get("after").unwrap().as_deref(), Some("compaction"));
    assert_eq!(s.get("key-49").unwrap().as_deref(), Some("round 4 value 49"));
}

#[test]
fn truncated_tail_is_recovered() {
    let d = TempDir::new("tail");
    {
        let mut s = Store::open(&d.0).unwrap();
        s.put("a", "1").unwrap();
        s.put("b", "2").unwrap();
    }
    let log = d.0.join(LOG_NAME);
    let good = fs::metadata(&log).unwrap().len();
    let mut f = OpenOptions::new().append(true).open(&log).unwrap();
    f.write_all(&kvlog::Record::put("c", "3333").encode()[..9]).unwrap();
    drop(f);
    let mut s = Store::open(&d.0).unwrap();
    assert_eq!(s.stats().truncated_tail_bytes, 9);
    assert_eq!(fs::metadata(&log).unwrap().len(), good);
    s.put("c", "3").unwrap();
    assert_eq!(s.get("c").unwrap().as_deref(), Some("3"));
}

#[test]
fn corruption_in_the_middle_is_reported() {
    let d = TempDir::new("corrupt");
    {
        let mut s = Store::open(&d.0).unwrap();
        s.put("first", "aaaa").unwrap();
        s.put("second", "bbbb").unwrap();
        s.put("third", "cccc").unwrap();
    }
    let log = d.0.join(LOG_NAME);
    let mut bytes = fs::read(&log).unwrap();
    let second_at = kvlog::Record::put("first", "aaaa").encode().len();
    bytes[second_at + 12] ^= 0x55;
    fs::write(&log, &bytes).unwrap();
    match Store::open(&d.0) {
        Err(Error::Corrupt { offset, reason }) => {
            assert_eq!(offset, second_at as u64);
            assert_eq!(reason, "checksum mismatch");
        }
        Err(e) => panic!("unexpected error {e}"),
        Ok(_) => panic!("corruption not detected"),
    }
}

#[test]
fn validation_and_prefix_scan() {
    let d = TempDir::new("misc");
    let mut s = Store::open(&d.0).unwrap();
    assert!(matches!(s.put("", "x"), Err(Error::EmptyKey)));
    assert!(matches!(s.put(&"k".repeat(70_000), "x"), Err(Error::KeyTooLong(70_000))));
    s.put("cfg:a", "1").unwrap();
    s.put("cfg:b", "2").unwrap();
    s.put("other", "3").unwrap();
    let m = s.scan_prefix("cfg:").unwrap();
    assert_eq!(m.into_iter().collect::<Vec<_>>(), vec![("cfg:a".into(), "1".into()), ("cfg:b".into(), "2".into())]);
}

#[test]
fn auto_compaction() {
    let d = TempDir::new("auto");
    let opts = Options { auto_compact_ratio: 0.5, auto_compact_min_bytes: 4096, ..Options::default() };
    let mut s = Store::open_with(&d.0, opts).unwrap();
    for i in 0..2000 {
        s.put("hot", &format!("value {i}")).unwrap();
    }
    assert!(s.stats().compactions > 0);
    assert!(s.stats().log_bytes < 8192);
    assert_eq!(s.get("hot").unwrap().as_deref(), Some("value 1999"));
}
