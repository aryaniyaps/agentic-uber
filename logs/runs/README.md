# Action log samples

Each `console` / `web` start appends a new `*.jsonl` file here (`ACTION_LOG_DIR` overrides the directory).

**For grading**, only these two files are checked in (paired with `docs/transcripts/`):

- `20260521T052521Z.jsonl` — happy path, cancellation, bad-address audit
- `20260521T054301Z.jsonl` — price comparison, surge / `fare_updated`

New local runs are gitignored; path is printed at startup (`action log: ...`).
