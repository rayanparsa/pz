# Development

```bash
make test          # unit tests
make -j2 e2e       # real bash and zsh sessions with their own HOME
make lint          # golangci-lint
make screenshots   # redraw docs/assets from the real output of pz
```

- `scripts/check-repo.sh` checks the repository rules. CI runs it too.
- When the output of a command changes, run `make screenshots` and commit the new images.
- Pushing a `v*` tag publishes a release.
