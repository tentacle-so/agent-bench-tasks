use std::fmt;
use std::io;

/// Errors returned by the store.
#[derive(Debug)]
pub enum Error {
    Io(io::Error),
    /// A record that cannot be decoded (bad checksum, impossible lengths, invalid UTF-8) at a file offset.
    Corrupt { offset: u64, reason: &'static str },
    KeyTooLong(usize),
    ValueTooLong(usize),
    EmptyKey,
}

impl fmt::Display for Error {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Error::Io(e) => write!(f, "i/o error: {e}"),
            Error::Corrupt { offset, reason } => write!(f, "corrupt record at offset {offset}: {reason}"),
            Error::KeyTooLong(n) => write!(f, "key too long ({n} bytes, max {})", crate::record::MAX_KEY),
            Error::ValueTooLong(n) => write!(f, "value too long ({n} bytes, max {})", crate::record::MAX_VALUE),
            Error::EmptyKey => write!(f, "empty key"),
        }
    }
}

impl std::error::Error for Error {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        match self {
            Error::Io(e) => Some(e),
            _ => None,
        }
    }
}

impl From<io::Error> for Error {
    fn from(e: io::Error) -> Self {
        Error::Io(e)
    }
}

pub type Result<T> = std::result::Result<T, Error>;
