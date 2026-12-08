# Development

Go 1.26+, Docker with Compose, restic.

```sh
go build ./...
go vet ./...
go test ./... -race
golangci-lint run
docker build -f deploy/Dockerfile -t stackbelay:dev .
scripts/e2e-local.sh      # worker pipeline against the local Docker daemon
scripts/e2e-dispatch.sh   # manager + worker containers through the web UI
scripts/e2e-self.sh       # StackBelay backs up and restores itself
scripts/e2e-update.sh     # update and compose-apply jobs: success, rollback, no backup
scripts/e2e-migrate.sh    # moving a stack between two simulated hosts
```

Development guidelines: [`CLAUDE.md`](../CLAUDE.md). Internals:
[Architecture](architecture.md), [Data model](data-model.md),
[Security model](security.md).

Please report vulnerabilities privately, see [SECURITY.md](../SECURITY.md).
