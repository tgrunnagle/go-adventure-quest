# Provenance

This repository started as a copy of [go-towerfall](https://github.com/tgrunnagle/go-towerfall) at
commit `50edde36d97ecda82a6db9d54507aa70289abe65` (2026-12-27). Its history was not imported.

The commit "chore: import go-towerfall at 50edde3" holds the files unmodified. These were left out:

| Left out | Why |
| --- | --- |
| `bot2/models/`, `bot2/reference/` | Models trained for another game. An empty registry and a rule-based difficulty map take their place |
| `k8s/`, and `k8s.yml` | Nothing to deploy yet |
| `release.yml`, `release-images.yml`, `image-scan.yml` | Nothing to release yet |
| `tools/blender-mcp/`, `docs/images/` | Not needed |

Some comments still mention releases or Kubernetes.

To find later engine fixes to port by hand, run this in a go-towerfall checkout:

```bash
git log --oneline 50edde3..origin/main -- backend/ bot2/ frontend/
```
