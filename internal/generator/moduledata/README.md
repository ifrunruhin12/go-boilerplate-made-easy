# Generated application module metadata

The `.mod` and `.sum` pairs are for the HTTP/database/Redis combinations in
the generator. OpenAPI and Docker use the same Go dependency graph. Pure
stdlib projects have no checksum file. The module directive is replaced
with the selected project module at generation time.

Update the curated versions in `../templates/base/go.mod.tmpl` before
refreshing the matching module files. From the repository root, run this
command with Go 1.24 installed and a trusted module proxy or a complete cache.

```sh
GBME_REFRESH_MODULE_DATA=1 GBME_MODULE_GO=/path/to/go1.24/bin/go \
  go test -count=1 -run '^TestRefreshModuleData$' ./internal/generator
```

The refresh resolves generated packages and tests across Linux, macOS, and
Windows. It checks the Go directive and all curated versions before writing
the new snapshots. Review the module diffs and run the executable matrix.
