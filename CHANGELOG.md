# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [3.0.0] - 2026-12-15
### Changed
- **Breaking:** Bump module path to `github.com/thalesfsp/httpclient/v3`.
- **Breaking:** Migrate `customerror` v1 to `github.com/thalesfsp/customerror/v2` (`v2.3.0`).
- **Breaking:** Move Elastic APM trace correlation out of core into the opt-in nested Go module `github.com/thalesfsp/httpclient/apm/v3` (`apm/v3.0.0`), removing `go.elastic.co/apm` and its `init()` side effects from core `httpclient`.
- Upgrade `concurrentloop` to `v1.6.0` and `validation` to `v0.1.0`, wiring `WithRedactItemInError`, `WithWaitOnCancel`, and `WithFailFast`.

## [2.3.0] - 2026-12-14
### Added
- Dependency-free `tracing` correlation hook, `ParallelGetFailFast`, `sypl/v2` fast-gate and `processor.Redact`, `ctx.Err()` entry checks, `retrier.RunCtx` backoff cancellation, and `newClient` metric registration ordering.
### Fixed
- Bound unnamed default-client metrics to three shared counters while preserving
  unique client names and User-Agent values and existing named-client metrics.
- Run the full local lint, race test and coverage target in CI with a pinned linter.

### Changed
- Require patched Go 1.26.11 and update compatible dependencies.

## [1.0.0] - 2023-02-08
### Added
- First release.
