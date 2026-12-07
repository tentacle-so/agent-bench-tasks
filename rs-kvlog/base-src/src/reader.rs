//! Sequential scan of a log buffer.

use crate::record::{DecodeError, Record};

/// One step of a scan.
#[derive(Debug, PartialEq, Eq)]
pub enum Item {
    Record { offset: u64, len: usize, record: Record },
    /// The log ends with an incomplete record (a crash during a write) starting at `offset`.
    TruncatedTail { offset: u64 },
    /// An undecodable record that is not at the end of the log.
    Corrupt { offset: u64, error: DecodeError },
}

/// Iterates the records of a whole log file held in memory. Stops after a truncated tail or a corrupt record.
pub struct Scanner<'a> {
    buf: &'a [u8],
    pos: usize,
    done: bool,
}

impl<'a> Scanner<'a> {
    pub fn new(buf: &'a [u8]) -> Self {
        Scanner { buf, pos: 0, done: false }
    }
}

impl<'a> Iterator for Scanner<'a> {
    type Item = Item;

    fn next(&mut self) -> Option<Item> {
        if self.done || self.pos >= self.buf.len() {
            return None;
        }
        let offset = self.pos as u64;
        match Record::decode(&self.buf[self.pos..]) {
            Ok((record, len)) => {
                self.pos += len;
                Some(Item::Record { offset, len, record })
            }
            Err(DecodeError::Truncated) => {
                self.done = true;
                Some(Item::TruncatedTail { offset })
            }
            Err(error) => {
                self.done = true;
                Some(Item::Corrupt { offset, error })
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn scan_with_truncated_tail() {
        let mut buf = Record::put("a", "1").encode();
        let second = buf.len() as u64;
        buf.extend_from_slice(&Record::put("b", "22").encode());
        let third = buf.len() as u64;
        let partial = Record::put("c", "333").encode();
        buf.extend_from_slice(&partial[..6]);
        let items: Vec<Item> = Scanner::new(&buf).collect();
        assert_eq!(items.len(), 3);
        assert!(matches!(&items[1], Item::Record { offset, .. } if *offset == second));
        assert_eq!(items[2], Item::TruncatedTail { offset: third });
    }
}
