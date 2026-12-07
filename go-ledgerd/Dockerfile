# hc-task-go-ledgerd: the agent's starting repo at /work/repo (one "base" commit, no history), toolchain + warm caches.
# Build context = tasks/go-ledgerd (only base-src/ is copied; hidden/, reference.patch and NOTES.md never enter the image).
# Network is needed only to pull the base image; nothing is downloaded at run or grade time (stdlib only, GOPROXY=off).
FROM golang:1.23-bookworm
RUN apt-get update && apt-get install -y --no-install-recommends git python3 procps ca-certificates && rm -rf /var/lib/apt/lists/*
ENV GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=mod CGO_ENABLED=1
RUN git config --global user.email bench@local && git config --global user.name bench \
 && git config --global init.defaultBranch main && git config --global --add safe.directory /work/repo
WORKDIR /work/repo
COPY base-src/ /work/repo/
RUN git init -q && git add -A && git commit -qm base \
 && go vet ./... && go test -race -count=1 ./... && git status --short
