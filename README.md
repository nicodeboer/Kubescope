# Kubescope

[![CI](https://github.com/nicodeboer/Kubescope/actions/workflows/ci.yml/badge.svg)](https://github.com/nicodeboer/Kubescope/actions/workflows/ci.yml)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

A desktop UI for Kubernetes that shows you not only **what** is running, but also **why** things are connected, and how to do the same with `kubectl`.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshot-dark.png">
  <img alt="Kubescope showing the broken demo shop in the light theme" src="docs/screenshot-light.png">
</picture>

The screenshot follows your GitHub theme. Light: [docs/screenshot-light.png](docs/screenshot-light.png). Dark: [docs/screenshot-dark.png](docs/screenshot-dark.png).

Built with [Wails v2](https://wails.io): a Go backend (client-go) and a Vue 3/TypeScript frontend in one native binary.

## Features

- **Contexts and namespaces** from your own kubeconfig (`KUBECONFIG` or `~/.kube/config`). Kubescope stores no credentials of its own, and logs in the way `kubectl` does, including exec plugins such as `kubelogin`.
- **Works with limited rights**: Kubescope asks the API server what you may read (`SelfSubjectAccessReview`, the same as `kubectl auth can-i`). Without cluster-wide rights it loads per namespace and skips the kinds you cannot read; without the right to list namespaces you type the name, which is remembered per context. A banner names the kinds that were skipped; lines that depend on them are missing from the graph.
- **Live relationship graph** per namespace, driven by informers (watch) and debounced to the UI:
  - `owns`: ownerReferences (Deployment → ReplicaSet → Pod)
  - `selects`: Service selector → Pods
  - `routes`: Ingress → Service
  - `mounts` / `env`: Pod → ConfigMap / Secret / PVC
  - `runs as`: Pod → ServiceAccount (hidden by default, toggle with the `SA` chip)
- **Kind filters**: the coloured chips above the graph (`ING`, `SVC`, `DEP`, `STS`, `DS`, `RS`, `POD`, `CM`, `SEC`, `PVC`, `SA`) show or hide a kind; the colours match the badges on the nodes. The **`?`** button opens a legend that explains every kind, *Whole chain* vs *Direct*, and the line types.
- **Diagnostics on the nodes**: selectors that match nothing (with near-miss detection for typos), references to objects that do not exist, ImagePullBackOff/CrashLoopBackOff/OOMKilled, and pods that cannot be scheduled. Built-in objects that are fine by design (the `kube-root-ca.crt` ConfigMap in every pod's token volume, the selector-less `kubernetes` Service in `default`) are not flagged.
- **Details panel**: a plain-language explanation per kind (what it is, which fields matter, common pitfalls), labels, the matching `kubectl` commands (click to copy), events and YAML.
- **Highlight the whole chain**: select an object and everything it is part of lights up, from Ingress to ConfigMap. The arrows are followed in their direction (with Pods as the pivot), so a shared Secret or ServiceAccount does not light up the entire namespace. **Direct** shows only the immediate neighbours.
- **Live logs** for pods (Logs tab): follows the stream, container picker, `--previous` for the run before a crash, filter, error/warning colouring, autoscroll that pauses when you scroll up, and the matching `kubectl logs` command. Drag the panel edge to make it wider.
- **kubectl activity**: the button in the header opens a scrollable panel at the bottom that lists every call Kubescope makes as the equivalent `kubectl` command, with the result (ok or error), the duration and the output (click an entry to expand it). Identical consecutive calls are merged into one entry with a counter; the copy icon puts one line on the clipboard, *Clear* empties the list. Drag the separator above the panel to make it taller or shorter; the height is remembered.
- Click a **line** to see why two objects are related (e.g. `spec.selector app=web matches the pod's labels`).
- **Read-only by default.** Click `read-only` in the header to enable writes for the current connection; every new connection starts read-only again, and the Go backend enforces this too.
- **Write actions with a dry-run first**: *scale* (Deployment, StatefulSet) and *rollout restart* (also DaemonSet). Kubescope sends the change as a server-side dry-run and shows the diff, the patch and the equivalent `kubectl` command. Apply sends exactly that patch, pinned to the reviewed `resourceVersion`: if the object changed in the meantime, the API server rejects it and you review again. Warnings for scaling to 0 and for HorizontalPodAutoscalers that would override your replica count.
- **Production guard**: contexts whose name looks like production (`prod`, `production`, `prd`, `live`) get a red marker, and every change requires typing the object name.
- Secrets are loaded as metadata only (metadata informer), never with their values.
- **English and Dutch**: pick the language in the header, left of the theme buttons; the choice is remembered. English is the base language. Kubernetes terms and messages from the cluster stay as they are.
- **Light, dark and system theme**: the three buttons at the right of the header. *System* follows your OS setting live; the choice is remembered.

## Connection problems

Kubescope uses your kubeconfig as it is. If `kubectl --context <name> get pods -n <namespace>` does not work, sign in first (on AKS: `az login`).

- **"cannot reach cluster"**: the API server did not answer or refused the login. Check the VPN or network and your login.
- **"not loaded within 30s"**: the login worked, but the first load did not finish. The message names each kind with the error, or says that it is still loading (slow connection or large cluster).
- **No read rights**: see *Works with limited rights* above. After your rights change (for example after activating a role), switch to another context and back, or restart Kubescope.

The full message is in the *kubectl activity* panel; the copy icon puts it on the clipboard.

## Translations

English is the base language and is written in the code. A new language needs a dictionary in `frontend/src/lib/` (like `nl.ts`), registered in `lib/i18n.ts`, and one in `internal/i18n/` (like `nl.go`), registered in `i18n.go`. The tests fail when a Dutch text is missing.

## Icon

The source is `build/appicon.svg`. To regenerate the PNG and the Windows icon after changing it, run from the project root:

```bash
magick -background none -density 192 build/appicon.svg -resize 1024x1024 build/appicon.png
magick build/appicon.png -define icon:auto-resize=256,128,64,48,32,16 build/windows/icon.ico
```

`wails build` turns `build/appicon.png` into the macOS `.icns` automatically. The browser favicon is `frontend/public/favicon.svg`, which is a copy of the same design.

## Project layout

```
main.go, app.go           Wails app and bound methods (Contexts, Connect, Namespaces, Graph, Details,
                          StartLogs/StopLogs, SetWritesEnabled, SetLanguage, PlanAction/ApplyPlan, Activity/ClearActivity)
internal/graph            Relationship engine: pure function, objects in → nodes/edges + warnings out
internal/kube             kubeconfig, access checks, informers (cluster-wide or per namespace), events,
                          YAML from the cache, write actions (dry-run/apply), log streams, activity log
internal/explain          Explanations per kind and kubectl equivalents
internal/i18n             Translations of the backend texts (nl.go); English is written in the code
frontend/src              Vue 3 + Vue Flow (graph) + dagre (layout); lib/chain.ts = chain logic,
                          lib/kinds.ts = kind colours and descriptions, lib/theme.ts = theme,
                          lib/i18n.ts + nl.ts = translations,
                          lib/activity.ts = copying an activity line
build/                    App icon (appicon.svg/png, windows/icon.ico) and platform build files
docs/                     README screenshots (light and dark)
demo/broken-shop.yaml     Practice scenario with deliberate mistakes
```

## Requirements

- Go 1.27+ (with an older Go from 1.21 on and `GOTOOLCHAIN=auto` it is downloaded automatically)
- Node 22.18+ or 24.11+
- Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- Linux: `libgtk-3-dev` and `libwebkit2gtk-4.1-dev` (see `wails doctor`). macOS/Windows: nothing extra.

## Running

```bash
wails dev                       # macOS / Windows
wails dev -tags webkit2_41      # Linux with webkit2gtk 4.1 (Ubuntu 24.04+, Debian 13)
```

In dev mode you can also use your browser at http://localhost:34115 (Vue devtools work there).

Building:

```bash
wails build                     # output in build/bin/
wails build -tags webkit2_41    # Linux
```

Tests:

```bash
go test ./...                  # relationship engine, explanations, access checks, write actions, logs, activity log, translations
(cd frontend && npm test)      # chain logic and translations (vitest)
```

## CI

Every push and pull request runs the Go and frontend tests, then builds the app for Linux, macOS (universal) and Windows with Wails. The binaries are attached to the workflow run as artifacts (unsigned: macOS and Windows will warn on first start).

A separate *Security* workflow runs CodeQL (Go, TypeScript/JavaScript and GitHub Actions), `govulncheck` for the Go code, `npm audit` for the production frontend dependencies, and a dependency review on pull requests. It runs on every push and pull request to `main` and weekly. Dependabot checks Go, npm and GitHub Actions dependencies weekly (`.github/dependabot.yml`), and Dependabot alerts and security updates are enabled for the repository.

## Releasing

First set `productVersion` in `wails.json` to the new version (it ends up in the app metadata; the CI does not take it from the tag). Then push a version tag, or create a release with a new `v*` tag in the GitHub UI:

```bash
git tag -a vX.Y.Z -m "Kubescope vX.Y.Z" && git push origin vX.Y.Z
```

The CI then builds all three platforms and attaches the packages and `SHA256SUMS` to the release. If a tag build did not start, run the *CI* workflow manually on the tag (Actions → CI → Run workflow).

## Practice

With a local cluster (kind, k3d, minikube, Docker Desktop or OrbStack with Kubernetes enabled, context `orbstack`):

```bash
kind create cluster
kubectl apply -f demo/broken-shop.yaml
wails dev
```

Pick namespace `shop` and look for the red borders. The mistakes are described at the top of `demo/broken-shop.yaml`. Fix them with `kubectl` and watch the graph update live.

## Roadmap

1. More write actions: edit a ConfigMap, rollback to a previous ReplicaSet, delete a pod (with the same dry-run → diff → confirm flow)
2. Exec into a container (xterm.js)
3. Timeline of events and rollouts per workload
4. Field descriptions live from the cluster's OpenAPI schema (so CRDs work too)
5. RBAC explorer ("what may this ServiceAccount do?") via `SelfSubjectAccessReview`
6. Jobs/CronJobs, HPAs, NetworkPolicies and EndpointSlices in the graph

## License

Copyright 2026 nicodeboer.

Licensed under the [Apache License, Version 2.0](LICENSE): you may use, modify and distribute Kubescope, also commercially, as long as you keep the license and the [NOTICE](NOTICE) and state your changes.
