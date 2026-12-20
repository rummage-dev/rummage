## What

<!-- One sentence: what does this PR do? -->

## Why

<!-- Why is this change needed? Link issues if applicable. -->

## Test plan

<!-- How did you verify this works? -->

## Checklist

- [ ] Branched from `main`, one logical change
- [ ] `gofmt -l .` prints nothing
- [ ] `go vet ./...` passes
- [ ] `golangci-lint run ./...` passes
- [ ] `go test -race -count=1 ./...` passes
- [ ] Any new render path passes untrusted strings through `sanitizeControl` and has a case in `security_test.go`
- [ ] Public API changes have godoc comments and are reflected in `README.md` and `docs/API.md`
