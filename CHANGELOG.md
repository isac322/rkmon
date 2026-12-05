# Changelog

All notable changes to **rkmon** are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Mali GPU busy% on mainline panthor kernels via the `devfreq_monitor` ftrace tracepoint. Rockchip BSP/Radxa kernels expose `/sys/class/devfreq/<gpu>/load`, but mainline (e.g. 6.12 rockchip) has no `load` file, so GPU utilization could not be shown. When the `load` file is absent, the collector now reads busy% and real frequency from the tracepoint (root-only, since enabling it requires write access to tracefs). The collector pins `trace_clock` to `mono`, treats only fresh events as current load, and restores the prior clock and disables the tracepoint on `Close`. GPU devfreq node discovery now keys off `cur_freq` rather than the BSP-only `load` file.

## [0.4.0] - 2026-09-11

### Added

- Configured clock-rate visibility for RK3588 media accelerators: RKVDEC, RKVENC, AV1 decoder, JPEG decoder, four JPEG encoder cores, and RGA2/RGA3 cores from debugfs (`/sys/kernel/debug/clk/*/clk_rate`) (#12).
- Section and tier visibility persistence under `$XDG_CONFIG_HOME/rkmon/config.json` (falling back to `~/.config/rkmon/config.json`) with atomic write and 0600 permissions (#12).
- Reversible `p` max-performance toggle for supported CPU, GPU, NPU, and DDR governors; previous settings are restored when disabled or on exit (#12).
- Panthor GPU devfreq driver support (`fb000000.gpu-panthor`) (#9).
- Support for additional generic RK3588 GPU devfreq path (`fb000000.gpu`) with fallback discovery mechanism (#11).

### Fixed

- **Stop polling `/proc/mpp_service/sessions-summary` (#14)**.
  Rockchip's BSP MPP driver races session teardown against
  `mpp_show_session_summary`: `vepu_dump_session` can `down_read` a NULL
  `rw_semaphore` and Oops. VPU load% still comes from
  `/proc/mpp_service/load`; sudoless tasks/s still comes from per-engine
  `task_count`.

### Changed

- Upgrade toolchain to Go 1.27 and update dependencies including `golangci-lint` to v2.13.2 (#15).
- Simplify CI test job name to avoid workflow configuration churn on Go upgrades (#16).

## [0.3.1] - 2026-06-13

### Performance

- **Snapshot collector: -78% time, -86% memory, -62% allocations** on RK3588
  (apples-to-apples vs prior commit on the same `charm.land/bubbletea v2`
  stack).
  - Eliminated duplicate `/proc/stat` reads (readCPU + readCtxIRQ shared) and
    duplicate `/proc/meminfo` reads (readMem + readCMA shared).
  - Cached `cooling_device` type, `max_state`, and per-cooler `cur_state` path
    at first scan; per-tick reads now touch only the changing `cur_state`.
  - All hot /proc and /sys nodes now read via a persistent file-descriptor
    cache + `unix.Pread`, replacing per-call `os.Open`+`Read`+`Close`.
    Validated on rock5bp that persistent `pread` matches `os.ReadFile`
    semantics on every per-tick path: dynamic nodes (CPU stat, meminfo,
    diskstats, thermal/temp, …) update between reads as expected, and
    known idle/sticky nodes (rknpu_ondemand load, idle mpp_service) remain
    identical — same behaviour the previous `os.ReadFile` path showed.
  - The `golang.org/x/sys/unix` package is promoted from indirect to direct.
  - Live profile: `Syscall6` flat dropped from 26.7% to 18.0%.
  - Sustained CPU on rock5bp (same charm v2 baseline, 3-trial median):
    `--refresh=500ms`: 3.9% → 2.9%  (-26%)
    `--refresh=1s`:    2.4% → 1.8%  (-25%)
  - `BenchmarkSnapshot`: 3.58 ms/op (511 KB / 792 allocs) → 0.78 ms/op
    (69 KB / 301 allocs).

### Changed

- New exported `(*Collector).Close()` releases the persistent fd cache on UI
  shutdown; `cmd/rkmon` calls it after the bubbletea program returns. The
  micro-benchmark uses `b.Cleanup` to release fds at the end of the suite.

## [0.3.0] - 2026-06-12

Initial public release.

### Added

- **Core panels** — CPU per-core (big.LITTLE-aware), Memory (MEM/SWAP/DDR controller), GPU (Mali-G610), NPU (RKNPU with per-core load when run as root), VPU (Rockchip MPP umbrella: rkvenc/rkvdec/jpeg/av1d), RGA (2D accelerator), ISP (auto-shown when a camera is attached), thermal zones across all 7 sensors.
- **I/O tier** — per-disk read/write MB/s + utilization%, per-interface RX/TX MB/s, cooling-device throttle states (CPU/GPU/DMC).
- **System tier** — CMA pool, fan PWM, per-cluster CPU governor, PCIe link speed × width per device.
- **Kernel tier** — context switches/sec, per-CPU IRQ/sec.
- **Responsive layout** — auto-narrow (60–89 cols), normal (90–129), wide (130+), two-column (150+) with thermal/PCIe pinned to the right side.
- **Independent toggles** — `c m g n v a` for core sections, `i s k` (or `1 2 3`) for tiers; per-tier auto-show by terminal height when nothing is forced.
- **Scrollable main view** — `↑ ↓ j pgup pgdn space home end`; top/bottom border and 2-line footer pinned.
- **Multi-tab help** (`?`): Keybinds · Metrics · Stress tests (with concrete stress-ng/ffmpeg/iperf3/fio recipes per metric).
- **CLI** — `--once`, `--width`, `--refresh`, `--tiers`, `--no-color`, `--version`, `--help`.
- **Static linux/arm64 binary** — single ELF, `CGO_ENABLED=0`, `-trimpath -tags netgo,osusergo`, `-extldflags '-static' -s -w`. No shared library footprint, no Python/Node deps.
- **CI/CD** — GitHub Actions (`actions/checkout@v6`, `setup-go@v6`, `goreleaser-action@v7`, `golangci-lint-action@v9`, `upload-artifact@v7`). Static-link verification happens BEFORE the GoReleaser publish step so a non-static binary cannot reach a public release.
- **`.github/dependabot.yml`** — weekly grouped updates for `gomod` (`charm.land/*`, `golang.org/x/*`, `go-runtime`) and `github-actions` (`actions/*`, ecosystem), plus monthly no-op coverage for `gitsubmodule`. All groups emit Conventional Commits with scoped labels.
- **`.golangci.yml`** (v2 schema) — `errcheck`, `govet` (enable-all minus `fieldalignment`), `ineffassign`, `staticcheck`, `unused`, `misspell`, `unconvert`; `gofmt` + `gofumpt` as formatters. Replaces ad-hoc `gofmt`/`go vet` bash in CI.

### Notes

- Built on Charm `bubbletea v2` (`charm.land/bubbletea/v2 v2.0.7`) and `lipgloss v2` (`charm.land/lipgloss/v2 v2.0.4`), the declarative-View / pure-render generation of the stack.
- Go floor: 1.26.
- Verified end-to-end on a Radxa Rock 5B+ (RK3588, kernel 6.1.84 BSP).

[Unreleased]: https://github.com/isac322/rkmon/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/isac322/rkmon/releases/tag/v0.4.0
[0.3.1]: https://github.com/isac322/rkmon/releases/tag/v0.3.1
[0.3.0]: https://github.com/isac322/rkmon/releases/tag/v0.3.0
