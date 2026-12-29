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
| `bot2/models/`, `bot2/reference/` | Models trained for another game. An empty registry and a difficulty map without models take their place |
| `k8s/`, and `k8s.yml` | Nothing to deploy yet |
| `release.yml`, `release-images.yml`, `image-scan.yml` | Nothing to release yet |
| `tools/blender-mcp/`, `docs/images/` | Not needed |

## Network comparison

The results, curves and models of the comparison of policy networks are in
[`bot2/reference/network_comparison/`](https://github.com/tgrunnagle/go-towerfall/tree/50edde36d97ecda82a6db9d54507aa70289abe65/bot2/reference/network_comparison)
of the source.

## The archery in bot2

bot2 trained and ran bots for the archery until they were removed. The archery itself is still in the server
and the client. The last commit that has them in bot2 is
[`8eb24ee`](https://github.com/tgrunnagle/go-adventure-quest/tree/8eb24ee50722417db00ccb50862775d9baa4b1ba/bot2).
What was removed:

- the archery's adapter, controls, observation, reward, termination, state models and match formats
- teams in bot2's stepped rooms (the server still has them)
- the rule-based bot, its settings in the difficulty map, and its imitation
- the lineup trainer and the slot network
- the champion pipeline, the champion gate, the balance evaluation and the hiding test, with their commands
  (`bot model gate`, `balance`, `hiding-test`), scripts (`train_lineups.py`, `train_pipeline.py`,
  `train_free_for_all.py`), configs and architecture docs

bot2 refuses a config, a run record or a model of `game: archery`, and a record or model that names no game,
which dates from when the archery was the only one.

## Later fixes

Some comments still mention releases or Kubernetes.

To find later engine fixes to port by hand, run this in a go-towerfall checkout:

```bash
git log --oneline 50edde3..origin/main -- backend/ bot2/ frontend/
```
