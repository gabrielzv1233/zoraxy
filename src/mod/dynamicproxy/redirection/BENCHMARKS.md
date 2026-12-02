# Redirection baseline

Run from the repository's src directory using the Go toolchain specified by go.mod.

```sh
go test ./mod/dynamicproxy/redirection
go test -race ./mod/dynamicproxy/redirection
go test ./mod/dynamicproxy/redirection -run '^$' -bench '^BenchmarkBaseline' -benchmem -count=5 -benchtime=200ms > baseline.txt
```

Keep the same hardware, toolchain, GOMAXPROCS and benchmark options for comparisons. Record the commit SHA and machine details alongside raw results. Use benchstat to compare samples. The short benchmark duration above is a starting point; increase it if samples are noisy.

The fixtures generate deterministic, distinct hostnames, use in-memory rules, and call production matching and handler functions. Setup and fixture checks are outside timed loops. Handler benchmarks include response recorder allocations; matching benchmarks isolate lookup. Parallel benchmarks use read-only rule tables and independent response recorders.

## Current limitations to address separately

- The legacy sync.Map does not define traversal order, so first/last-position comparisons and overlapping regex precedence are not meaningful yet.
- Regex mode compiles patterns during each lookup and ignores the global case sensitivity and exact-match settings.
- IsRedirectable and HandleRedirect perform independent lookups. Device eligibility is checked only by IsRedirectable.
- Legacy regex input excludes the scheme and query; capture expansion and custom destination schemes are not supported.
- Path forwarding also forwards the query. Existing destination paths can be duplicated by forwarding.
- Concurrent benchmarks exercise read-only requests, not concurrent configuration mutations.

These limitations describe the existing implementation, not desired permanent behavior. New functionality should receive separate correctness tests. Preserve equivalent fixtures for direct performance comparisons across implementation checkpoints.

## Results

No baseline measurements recorded yet. Run against this test-only branch before merging performance changes. No network services or destination servers are required.
