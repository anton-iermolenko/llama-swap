# Inactive upstream workflows

These workflow definitions are retained for upstream comparison and merges.
GitHub Actions only discovers workflows under `.github/workflows/`, so files
in this directory do not run.

This fork keeps only the manual `local-release.yml` workflow active. It packages
an existing `v<number>-local.<number>` tag for Linux and macOS on AMD64 and ARM64,
then publishes the archives and checksums. There are no scheduled jobs, push/PR
CI jobs, container builds, Helm publishing, or automatic Homebrew updates.

When integrating upstream changes, keep inherited workflows here rather than
restoring them to the active directory unless they are explicitly needed.
