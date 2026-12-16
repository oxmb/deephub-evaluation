# DeepHub evaluation

This repository evaluates [DeepHub](https://docs.deephub.io/docs/overview) as
the Location Service of the OX-Anchor positioning system. The question is buy
or build. Buy means DeepHub plus an own Position Solver, because DeepHub
accepts only positions and proximity updates, not raw measurements.

## Parts

- `upstream/deephub-basic-setup`: the
  [Flowcate basic setup](https://github.com/flowcate/deephub-basic-setup) as a
  pinned submodule. It runs DeepHub, the DeepHub UI and an Apache proxy.
- `compose.override.yaml`: takes the licence key from `.env`.
- `simulator`: a Go program. It creates a test hall, Thread routers as
  proximity zones, OX-Labels and a fence. Then it sends positions and
  proximity updates over the omlox WebSocket API.
- [EVALUATION.md](EVALUATION.md): the functional-fit checks and their results.

## Use

You need Docker, Go and `just`.

```sh
git submodule update --init
cp .env.example .env
```

Write your licence key into `.env`. Then start DeepHub, create the test hall
and open the UI:

```sh
just
```

Send simulated data until you press Ctrl-C:

```sh
just sim
```

`just --list` shows all recipes.
