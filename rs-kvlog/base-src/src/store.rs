//! The store: one append-only log file (`data.log`) in a directory and an in-memory index key → record offset.
//!
//! Opening scans the whole log to rebuild the index. A truncated record at the very end (crash during a write) is
//! cut off; any other undecodable record is reported as `Error::Corrupt`. Compaction rewrites the live records into
//! a new log and atomically replaces the old one.

use crate::compact;
use crate::error::{Error, Result};
use crate::reader::{Item, Scanner};
use crate::record::{Kind, Record, HEADER_LEN, MAX_KEY, MAX_VALUE};
use std::collections::{BTreeMap, HashMap};
use std::fs::{self, File, OpenOptions};
use std::io::{Read, Seek, SeekFrom, Write};
use std::path::{Path, PathBuf};

pub const LOG_NAME: &str = "data.log";

#[derive(Clone, Debug)]
pub struct Options {
    /// fsync after every write
    pub sync: bool,
    /// compact automatically when dead bytes exceed this fraction of the log (0 disables); checked on writes
    pub auto_compact_ratio: f64,
    /// ... and the log is at least this big
    pub auto_compact_min_bytes: u64,
}

impl Default for Options {
    fn default() -> Self {
        Options { sync: false, auto_compact_ratio: 0.0, auto_compact_min_bytes: 1 << 20 }
    }
}

#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct Stats {
    pub live_keys: usize,
    pub log_bytes: u64,
    pub live_bytes: u64,
    pub truncated_tail_bytes: u64,
    pub compactions: u64,
}

pub struct Store {
    dir: PathBuf,
    file: File,
    index: HashMap<String, (u64, u32)>, // key -> (offset, record length)
    tail: u64,
    live_bytes: u64,
    stats: Stats,
    opts: Options,
}

impl Store {
    pub fn open(dir: impl AsRef<Path>) -> Result<Store> {
        Store::open_with(dir, Options::default())
    }

    pub fn open_with(dir: impl AsRef<Path>, opts: Options) -> Result<Store> {
        let dir = dir.as_ref().to_path_buf();
        fs::create_dir_all(&dir)?;
        let path = dir.join(LOG_NAME);
        let mut file = OpenOptions::new().read(true).append(true).create(true).open(&path)?;
        let mut buf = Vec::new();
        file.read_to_end(&mut buf)?;
        let mut index = HashMap::new();
        let mut live_bytes = 0u64;
        let mut tail = buf.len() as u64;
        let mut truncated = 0u64;
        for item in Scanner::new(&buf) {
            match item {
                Item::Record { offset, len, record } => match record.kind {
                    Kind::Put => {
                        if let Some((_, old)) = index.insert(record.key, (offset, len as u32)) {
                            live_bytes -= old as u64;
                        }
                        live_bytes += len as u64;
                    }
                    Kind::Delete => {
                        if let Some((_, old)) = index.remove(&record.key) {
                            live_bytes -= old as u64;
                        }
                    }
                },
                Item::TruncatedTail { offset } => {
                    truncated = buf.len() as u64 - offset;
                    tail = offset;
                    file.set_len(offset)?;
                }
                Item::Corrupt { offset, error } => return Err(Error::Corrupt { offset, reason: error.reason() }),
            }
        }
        let stats = Stats { truncated_tail_bytes: truncated, ..Stats::default() };
        let mut s = Store { dir, file, index, tail, live_bytes, stats, opts };
        s.refresh_stats();
        Ok(s)
    }

    fn refresh_stats(&mut self) {
        self.stats.live_keys = self.index.len();
        self.stats.log_bytes = self.tail;
        self.stats.live_bytes = self.live_bytes;
    }

    pub fn path(&self) -> PathBuf {
        self.dir.join(LOG_NAME)
    }

    fn check(key: &str, value: &str) -> Result<()> {
        if key.is_empty() {
            return Err(Error::EmptyKey);
        }
        if key.len() > MAX_KEY {
            return Err(Error::KeyTooLong(key.len()));
        }
        if value.len() > MAX_VALUE {
            return Err(Error::ValueTooLong(value.len()));
        }
        Ok(())
    }

    fn append(&mut self, rec: &Record) -> Result<(u64, u32)> {
        let bytes = rec.encode();
        self.file.write_all(&bytes)?;
        if self.opts.sync {
            self.file.sync_data()?;
        }
        let at = self.tail;
        self.tail += bytes.len() as u64;
        Ok((at, bytes.len() as u32))
    }

    pub fn put(&mut self, key: &str, value: &str) -> Result<()> {
        Store::check(key, value)?;
        let (at, len) = self.append(&Record::put(key, value))?;
        if let Some((_, old)) = self.index.insert(key.to_string(), (at, len)) {
            self.live_bytes -= old as u64;
        }
        self.live_bytes += len as u64;
        self.refresh_stats();
        self.maybe_compact()
    }

    /// Delete a key; returns whether it existed.
    pub fn delete(&mut self, key: &str) -> Result<bool> {
        if !self.index.contains_key(key) {
            return Ok(false);
        }
        self.append(&Record::delete(key))?;
        if let Some((_, old)) = self.index.remove(key) {
            self.live_bytes -= old as u64;
        }
        self.refresh_stats();
        self.maybe_compact()?;
        Ok(true)
    }

    /// Read the record stored at `offset` of the current log.
    pub(crate) fn read_at(&self, offset: u64) -> Result<Record> {
        read_record(&self.file, offset)
    }

    pub fn get(&self, key: &str) -> Result<Option<String>> {
        match self.index.get(key) {
            None => Ok(None),
            Some(&(off, _)) => Ok(Some(self.read_at(off)?.value)),
        }
    }

    pub fn contains(&self, key: &str) -> bool {
        self.index.contains_key(key)
    }

    pub fn len(&self) -> usize {
        self.index.len()
    }

    pub fn is_empty(&self) -> bool {
        self.index.is_empty()
    }

    /// Keys in sorted order.
    pub fn keys(&self) -> Vec<String> {
        let mut k: Vec<String> = self.index.keys().cloned().collect();
        k.sort();
        k
    }

    /// Key/value pairs whose key starts with `prefix`, sorted by key.
    pub fn scan_prefix(&self, prefix: &str) -> Result<BTreeMap<String, String>> {
        let mut out = BTreeMap::new();
        for (k, &(off, _)) in &self.index {
            if k.starts_with(prefix) {
                out.insert(k.clone(), self.read_at(off)?.value);
            }
        }
        Ok(out)
    }

    pub fn stats(&self) -> Stats {
        self.stats.clone()
    }

    fn maybe_compact(&mut self) -> Result<()> {
        let r = self.opts.auto_compact_ratio;
        if r <= 0.0 || self.tail < self.opts.auto_compact_min_bytes {
            return Ok(());
        }
        let dead = self.tail - self.live_bytes;
        if dead as f64 / self.tail as f64 > r {
            self.compact()?;
        }
        Ok(())
    }

    /// Rewrite the log with only the live records (sorted by key).
    pub fn compact(&mut self) -> Result<()> {
        let tmp = self.dir.join(format!("{LOG_NAME}.compact"));
        let out = compact::rewrite(self, &tmp)?;
        fs::rename(&tmp, self.path())?;
        self.file = OpenOptions::new().read(true).append(true).open(self.path())?;
        self.index = out.index;
        self.tail = out.bytes;
        self.live_bytes = out.bytes;
        self.stats.compactions += 1;
        self.refresh_stats();
        Ok(())
    }

    pub(crate) fn live_offsets(&self) -> Vec<(String, u64)> {
        let mut v: Vec<(String, u64)> = self.index.iter().map(|(k, &(o, _))| (k.clone(), o)).collect();
        v.sort();
        v
    }
}

/// Read one record at `offset` of a log file (header first, then the announced body).
pub fn read_record(file: &File, offset: u64) -> Result<Record> {
    let mut f = file;
    f.seek(SeekFrom::Start(offset))?;
    let mut head = [0u8; HEADER_LEN];
    f.read_exact(&mut head).map_err(|_| Error::Corrupt { offset, reason: "truncated record" })?;
    let klen = u16::from_le_bytes(head[5..7].try_into().unwrap()) as usize;
    let vlen = u32::from_le_bytes(head[7..11].try_into().unwrap()) as usize;
    if vlen > MAX_VALUE {
        return Err(Error::Corrupt { offset, reason: "value length out of range" });
    }
    let mut buf = head.to_vec();
    buf.resize(HEADER_LEN + klen + vlen, 0);
    f.read_exact(&mut buf[HEADER_LEN..]).map_err(|_| Error::Corrupt { offset, reason: "truncated record" })?;
    Record::decode(&buf).map(|(r, _)| r).map_err(|e| Error::Corrupt { offset, reason: e.reason() })
}
