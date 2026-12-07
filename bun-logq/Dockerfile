# hc-task-bun-logq: the agent's starting repo at /work/repo (one "base" commit, no history), Bun (no npm deps).
# Build context = tasks/bun-logq (only base-src/ is copied; hidden/, reference.patch and NOTES.md never enter the image).
# Network is needed only to pull the base image; nothing is downloaded at run or grade time.
FROM oven/bun:1.4.5-debian
RUN apt-get update && apt-get install -y --no-install-recommends git python3 procps ca-certificates && rm -rf /var/lib/apt/lists/*
RUN git config --global user.email bench@local && git config --global user.name bench \
 && git config --global init.defaultBranch main && git config --global --add safe.directory /work/repo
WORKDIR /work/repo
COPY base-src/ /work/repo/
RUN git init -q && git add -A && git commit -qm base && bun test && git status --short
