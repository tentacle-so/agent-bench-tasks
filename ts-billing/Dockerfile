# hc-task-ts-billing: the agent's starting repo at /work/repo (one "base" commit, no history), Node 22 + node_modules
# installed from the committed package-lock.json. Build context = tasks/ts-billing (only base-src/ is copied; hidden/,
# reference.patch and NOTES.md never enter the image). Network is needed only at build time (base image + npm ci).
FROM node:22-bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends git python3 procps ca-certificates && rm -rf /var/lib/apt/lists/*
RUN git config --global user.email bench@local && git config --global user.name bench \
 && git config --global init.defaultBranch main && git config --global --add safe.directory /work/repo
ENV npm_config_offline=true npm_config_audit=false npm_config_fund=false npm_config_update_notifier=false CI=true
WORKDIR /work/repo
COPY base-src/ /work/repo/
RUN npm_config_offline=false npm ci --no-audit --no-fund \
 && git init -q && git add -A && git commit -qm base \
 && npx jest --ci && npx tsc --noEmit && git status --short
