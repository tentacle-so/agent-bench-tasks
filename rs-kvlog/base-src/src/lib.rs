//! kvlog: a small append-only key-value store.
//!
//! ```no_run
//! let mut s = kvlog::Store::open("/var/lib/myapp/kv").unwrap();
//! s.put("user:42", "{\"name\":\"Ada\"}").unwrap();
//! assert_eq!(s.get("user:42").unwrap().as_deref(), Some("{\"name\":\"Ada\"}"));
//! s.compact().unwrap();
//! ```

pub mod compact;
pub mod crc;
pub mod error;
pub mod reader;
pub mod record;
pub mod store;

pub use error::{Error, Result};
pub use record::{Kind, Record};
pub use store::{Options, Stats, Store};
