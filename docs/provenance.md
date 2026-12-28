# Provenance

This repository started as a copy of [go-towerfall](https://github.com/tgrunnagle/go-towerfall) at
commit `50edde36d97ecda82a6db9d54507aa70289abe65` (2026-12-27). Its history was not imported.

The pull request that imported it was squashed, so the unmodified files are not a commit on `main`.
To compare with them, fetch the pull request, whose commit `35b33b2` holds them:

```bash
git fetch origin refs/pull/1/head
git diff 35b33b2 HEAD -- backend/
```

These were left out:

| Left out | Why |
| --- | --- |
| `bot2/models/`, `bot2/reference/` | Models trained for another game. An empty registry and a rule-based difficulty map take their place |
| `k8s/`, and `k8s.yml` | Nothing to deploy yet |
| `release.yml`, `release-images.yml`, `image-scan.yml` | Nothing to release yet |
| `tools/blender-mcp/`, `docs/images/` | Not needed |

## Network comparison

The results, curves and models of the comparison of policy networks are in
[`bot2/reference/network_comparison/`](https://github.com/tgrunnagle/go-towerfall/tree/50edde36d97ecda82a6db9d54507aa70289abe65/bot2/reference/network_comparison)
of the source.

## Later fixes

Some comments still mention releases or Kubernetes.

To find later engine fixes to port by hand, run this in a go-towerfall checkout:

```bash
git log --oneline 50edde3..origin/main -- backend/ bot2/ frontend/
```
