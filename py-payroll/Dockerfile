# hc-task-py-payroll: the agent's starting repo at /work/repo (one "base" commit, no history), Python + pytest.
# Build context = tasks/py-payroll (only base-src/ is copied; hidden/, reference.patch and NOTES.md never enter the image).
# Network is needed only at build time (base image + pytest wheel); nothing is downloaded at run or grade time.
FROM python:3.12-slim-bookworm
RUN apt-get update && apt-get install -y --no-install-recommends git procps ca-certificates && rm -rf /var/lib/apt/lists/*
RUN pip install --no-cache-dir pytest==8.3.4 && python3 -m pytest --version
ENV PIP_NO_INDEX=1 PYTHONDONTWRITEBYTECODE=1
RUN git config --global user.email bench@local && git config --global user.name bench \
 && git config --global init.defaultBranch main && git config --global --add safe.directory /work/repo
WORKDIR /work/repo
COPY base-src/ /work/repo/
RUN git init -q && git add -A && git commit -qm base \
 && python3 -m pytest -q -p no:cacheprovider && git status --short
