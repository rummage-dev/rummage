## What

<!-- One sentence: what does this PR do? -->

## Why

<!-- Why is this change needed? Link issues if applicable. -->

## Test plan

<!-- How did you verify this works? -->

## Checklist

- [ ] Branched from `main`, one logical change
- [ ] `make ci` passes (gofmt, vet, golangci-lint, race-enabled tests)
- [ ] Any new render path keeps untrusted text as `core.SafeText` and has a case in `security_test.go` (and `internal/core/frame_test.go` for new `Frame` fields)
- [ ] Public API changes have godoc comments and are reflected in `README.md` and `docs/API.md`
