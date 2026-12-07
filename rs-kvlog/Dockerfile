# hc-task-rs-kvlog: the agent's starting repo at /work/repo (one "base" commit, no history), Rust toolchain, warm target/.
# The crate has NO external dependencies (Cargo.lock lists only itself), so nothing needs vendoring; CARGO_NET_OFFLINE
# makes any accidental registry access fail fast. Build context = tasks/rs-kvlog (only base-src/ is copied; hidden/,
# reference.patch and NOTES.md never enter the image). Network is needed only to pull the base image.
FROM rust:1.100-slim-bookworm
RUN apt-get update && apt-get install -y --no-install-recommends git python3 procps ca-certificates && rm -rf /var/lib/apt/lists/*
ENV CARGO_NET_OFFLINE=true CARGO_TERM_COLOR=never
RUN git config --global user.email bench@local && git config --global user.name bench \
 && git config --global init.defaultBranch main && git config --global --add safe.directory /work/repo
WORKDIR /work/repo
COPY base-src/ /work/repo/
RUN git init -q && git add -A && git commit -qm base \
 && cargo build --offline --all-targets && cargo test --offline && git status --short
