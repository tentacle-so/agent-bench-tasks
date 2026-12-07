//! kvlog DIR get KEY | put KEY VALUE | del KEY | keys [PREFIX] | compact | stats | dump

use kvlog::reader::{Item, Scanner};
use kvlog::{Kind, Store};
use std::process::ExitCode;

fn run(args: &[String]) -> kvlog::Result<ExitCode> {
    let usage = || {
        eprintln!("usage: kvlog DIR get KEY | put KEY VALUE | del KEY | keys [PREFIX] | compact | stats | dump");
        ExitCode::from(2)
    };
    if args.len() < 2 {
        return Ok(usage());
    }
    let dir = &args[0];
    let cmd = args[1].as_str();
    let rest = &args[2..];
    if cmd == "dump" {
        let buf = std::fs::read(std::path::Path::new(dir).join(kvlog::store::LOG_NAME))?;
        for item in Scanner::new(&buf) {
            match item {
                Item::Record { offset, len, record } => {
                    let k = if record.kind == Kind::Put { "PUT" } else { "DEL" };
                    println!("{offset:>10} {len:>6} {k} {:?} {:?}", record.key, record.value);
                }
                Item::TruncatedTail { offset } => println!("{offset:>10} truncated tail"),
                Item::Corrupt { offset, error } => println!("{offset:>10} CORRUPT: {}", error.reason()),
            }
        }
        return Ok(ExitCode::SUCCESS);
    }
    let mut s = Store::open(dir)?;
    match (cmd, rest) {
        ("get", [k]) => match s.get(k)? {
            Some(v) => println!("{v}"),
            None => return Ok(ExitCode::from(1)),
        },
        ("put", [k, v]) => s.put(k, v)?,
        ("del", [k]) => {
            if !s.delete(k)? {
                return Ok(ExitCode::from(1));
            }
        }
        ("keys", []) => s.keys().iter().for_each(|k| println!("{k}")),
        ("keys", [p]) => s.keys().iter().filter(|k| k.starts_with(p.as_str())).for_each(|k| println!("{k}")),
        ("compact", []) => {
            let before = s.stats().log_bytes;
            s.compact()?;
            println!("compacted {before} -> {} bytes", s.stats().log_bytes);
        }
        ("stats", []) => println!("{:?}", s.stats()),
        _ => return Ok(usage()),
    }
    Ok(ExitCode::SUCCESS)
}

fn main() -> ExitCode {
    let args: Vec<String> = std::env::args().skip(1).collect();
    match run(&args) {
        Ok(c) => c,
        Err(e) => {
            eprintln!("kvlog: {e}");
            ExitCode::from(3)
        }
    }
}
