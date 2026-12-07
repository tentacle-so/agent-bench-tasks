//! Compaction: copy the live records of a store, sorted by key, into a new log file.

use crate::error::Result;
use crate::record::HEADER_LEN;
use crate::store::Store;
use std::collections::HashMap;
use std::fs::File;
use std::io::{BufWriter, Write};
use std::path::Path;

/// Result of a rewrite: the new index (key -> (offset, length)) and the size of the new log.
pub struct Rewritten {
    pub index: HashMap<String, (u64, u32)>,
    pub bytes: u64,
}

/// Write the live records of `store` to `dest` (created or truncated) and fsync it.
pub fn rewrite(store: &Store, dest: &Path) -> Result<Rewritten> {
    let file = File::create(dest)?;
    let mut w = BufWriter::with_capacity(256 * 1024, file);
    let mut index = HashMap::new();
    let mut pos = 0u64;
    for (key, offset) in store.live_offsets() {
        let rec = store.read_at(offset)?;
        rec.write_to(&mut w)?;
        let len = (HEADER_LEN + rec.key.len() + rec.value.chars().count()) as u64;
        index.insert(key, (pos, len as u32));
        pos += len;
    }
    w.flush()?;
    w.get_ref().sync_all()?;
    Ok(Rewritten { index, bytes: pos })
}
