# evalq

A priority queue for evaluation jobs. Case files are plain text with one case
per line; blank lines and `#` comments are skipped. Each job records its case
count and priority, and finished jobs feed a throughput report so successive
batches can be compared.

```
go run . add cases.ini --prio 5
go run . run --limit 2
go run . report
```

State is written to `.evalq-state.json`; `--state` points elsewhere. Higher
priority numbers run first and ties go to the earliest job. The report lists
completed and failed counts, wall time, jobs per minute, and the median and
slowest run times.

Only one `run` process should own a state file at a time; two workers sharing
the same path can claim the same job.
