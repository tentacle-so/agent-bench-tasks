//! On-disk record format (little endian):
//!
//! ```text
//! +--------+------+---------+---------+-----------+-------------+
//! | crc u32| kind | key_len | val_len | key bytes | value bytes |
//! |        |  u8  |   u16   |   u32   |           |             |
//! +--------+------+---------+---------+-----------+-------------+
//! ```
//!
//! `crc` covers everything after it (kind .. end of value). Keys and values are UTF-8 strings. A delete record
//! (tombstone) has an empty value.

use crate::crc::Crc32;
use std::io::{self, Write};

pub const HEADER_LEN: usize = 4 + 1 + 2 + 4;
pub const MAX_KEY: usize = u16::MAX as usize;
pub const MAX_VALUE: usize = 16 * 1024 * 1024;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Kind {
    Put = 1,
    Delete = 2,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Record {
    pub kind: Kind,
    pub key: String,
    pub value: String,
}

/// Why a buffer does not hold a valid record.
#[derive(Debug, PartialEq, Eq)]
pub enum DecodeError {
    /// Fewer bytes than the header announces: a partial write at the end of the log.
    Truncated,
    BadChecksum,
    BadKind(u8),
    InvalidUtf8,
}

impl DecodeError {
    pub fn reason(&self) -> &'static str {
        match self {
            DecodeError::Truncated => "truncated record",
            DecodeError::BadChecksum => "checksum mismatch",
            DecodeError::BadKind(_) => "unknown record kind",
            DecodeError::InvalidUtf8 => "invalid UTF-8",
        }
    }
}

impl Record {
    pub fn put(key: impl Into<String>, value: impl Into<String>) -> Self {
        Record { kind: Kind::Put, key: key.into(), value: value.into() }
    }

    pub fn delete(key: impl Into<String>) -> Self {
        Record { kind: Kind::Delete, key: key.into(), value: String::new() }
    }

    fn header_body(&self) -> [u8; HEADER_LEN - 4] {
        let mut h = [0u8; HEADER_LEN - 4];
        h[0] = self.kind as u8;
        h[1..3].copy_from_slice(&(self.key.len() as u16).to_le_bytes());
        // length of the value
        h[3..7].copy_from_slice(&(self.value.chars().count() as u32).to_le_bytes());
        h
    }

    /// Write the encoded record.
    pub fn write_to<W: Write>(&self, w: &mut W) -> io::Result<()> {
        let head = self.header_body();
        let mut crc = Crc32::default();
        crc.update(&head);
        crc.update(self.key.as_bytes());
        crc.update(self.value.as_bytes());
        w.write_all(&crc.finish().to_le_bytes())?;
        w.write_all(&head)?;
        w.write_all(self.key.as_bytes())?;
        w.write_all(self.value.as_bytes())
    }

    /// The encoded record as a byte vector.
    pub fn encode(&self) -> Vec<u8> {
        let mut v = Vec::with_capacity(HEADER_LEN + self.key.len() + self.value.len());
        self.write_to(&mut v).expect("writing to a Vec cannot fail");
        v
    }

    /// Decode the record at the start of `buf`; returns it with the number of bytes it occupies.
    pub fn decode(buf: &[u8]) -> Result<(Record, usize), DecodeError> {
        if buf.len() < HEADER_LEN {
            return Err(DecodeError::Truncated);
        }
        let crc = u32::from_le_bytes(buf[0..4].try_into().unwrap());
        let kind = match buf[4] {
            1 => Kind::Put,
            2 => Kind::Delete,
            k => return Err(DecodeError::BadKind(k)),
        };
        let klen = u16::from_le_bytes(buf[5..7].try_into().unwrap()) as usize;
        let vlen = u32::from_le_bytes(buf[7..11].try_into().unwrap()) as usize;
        let total = HEADER_LEN + klen + vlen;
        if buf.len() < total {
            return Err(DecodeError::Truncated);
        }
        let mut h = Crc32::default();
        h.update(&buf[4..total]);
        if h.finish() != crc {
            return Err(DecodeError::BadChecksum);
        }
        let key = std::str::from_utf8(&buf[HEADER_LEN..HEADER_LEN + klen]).map_err(|_| DecodeError::InvalidUtf8)?;
        let value = std::str::from_utf8(&buf[HEADER_LEN + klen..total]).map_err(|_| DecodeError::InvalidUtf8)?;
        Ok((Record { kind, key: key.to_string(), value: value.to_string() }, total))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn round_trip() {
        for r in [Record::put("user:1", "alice"), Record::delete("user:1"), Record::put("k", "")] {
            let b = r.encode();
            let (d, n) = Record::decode(&b).unwrap();
            assert_eq!(d, r);
            assert_eq!(n, b.len());
        }
    }

    #[test]
    fn truncated_and_corrupt() {
        let b = Record::put("key", "value").encode();
        assert_eq!(Record::decode(&b[..5]), Err(DecodeError::Truncated));
        assert_eq!(Record::decode(&b[..b.len() - 1]), Err(DecodeError::Truncated));
        let mut c = b.clone();
        let last = c.len() - 1;
        c[last] ^= 0xFF;
        assert_eq!(Record::decode(&c), Err(DecodeError::BadChecksum));
        let mut k = b;
        k[4] = 9;
        assert_eq!(Record::decode(&k), Err(DecodeError::BadKind(9)));
    }

    #[test]
    fn decode_ignores_trailing_bytes() {
        let mut b = Record::put("a", "1").encode();
        let n = b.len();
        b.extend_from_slice(&Record::put("b", "2").encode());
        assert_eq!(Record::decode(&b).unwrap().1, n);
    }
}
