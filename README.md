# Kubescope

Een desktop-UI voor Kubernetes die je niet alleen laat zien **wat** er draait, maar ook **waarom** dingen met elkaar verbonden zijn en hoe je hetzelfde met `kubectl` doet.

![Kubescope](docs/screenshot.png)

Gebouwd met [Wails v2](https://wails.io): Go-backend (client-go) + Vue 3/TypeScript-frontend in één native binary.

## Wat zit er in dit skelet

- **Contexten en namespaces** uit je eigen kubeconfig (`KUBECONFIG` of `~/.kube/config`). Kubescope slaat zelf geen credentials op.
- **Live relatiegrafiek** per namespace, via informers (watch), gedebounced naar de UI:
  - `owns`: ownerReferences (Deployment → ReplicaSet → Pod)
  - `selects`: Service-selector → Pods
  - `routes`: Ingress → Service
  - `mounts` / `env`: Pod → ConfigMap / Secret / PVC
  - `runs as`: Pod → ServiceAccount (standaard verborgen, aan te zetten met de `SA`-chip)
- **Diagnose op de nodes**: selectors die niets matchen (met "bijna-match"-detectie voor typfouten), verwijzingen naar objecten die niet bestaan, ImagePullBackOff/CrashLoopBackOff/OOMKilled en pods die niet gescheduled zijn.
- **Detailpaneel**: uitleg per kind (wat is het, welke velden doen ertoe, valkuilen), labels, de bijbehorende `kubectl`-commando's (klik = kopiëren), events en YAML.
- **Hele keten oplichten**: selecteer een object en alles waar het deel van uitmaakt licht op, van Ingress tot ConfigMap. De richting van de pijlen wordt gevolgd (met Pods als draaipunt), zodat een gedeelde Secret of ServiceAccount niet de hele namespace laat oplichten. Met **Direct** zie je alleen de directe buren.
- Klik op een **lijn** om te zien waarom twee objecten verbonden zijn (bijv. `spec.selector app=web matches the pod's labels`).
- **Read-only**: er wordt niets in het cluster gewijzigd. Secrets worden alleen als metadata geladen (metadata-informer), nooit met waarden.

## Structuur

```
main.go, app.go           Wails-app en gebonden methodes (Contexts, Connect, Graph, Details)
internal/graph            Relatie-engine: pure functie, objecten in → nodes/edges + waarschuwingen uit
internal/kube             kubeconfig, informers, events, YAML uit de cache
internal/explain          Uitleg per kind en kubectl-equivalenten
frontend/src              Vue 3 + Vue Flow (grafiek) + dagre (layout); lib/chain.ts = ketenlogica
demo/broken-shop.yaml     Oefenscenario met bewuste fouten
```

## Vereisten

- Go 1.24+ (go.mod vraagt 1.26; met `GOTOOLCHAIN=auto` wordt die automatisch gedownload)
- Node 20+
- Wails CLI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- Linux: `libgtk-3-dev` en `libwebkit2gtk-4.1-dev` (zie `wails doctor`). macOS/Windows: niets extra.

## Draaien

```bash
wails dev                       # macOS / Windows
wails dev -tags webkit2_41      # Linux met webkit2gtk 4.1 (Ubuntu 24.04+, Debian 13)
```

In dev-modus kun je ook in je browser werken op http://localhost:34115 (Vue devtools werken dan gewoon).

Bouwen:

```bash
wails build                     # resultaat in build/bin/
wails build -tags webkit2_41    # Linux
```

Tests:

```bash
go test ./...                  # relatie-engine, kubectl-uitleg
(cd frontend && npm test)      # ketenlogica (vitest)
```

## Oefenen

Met een lokaal cluster (kind, k3d, minikube of Docker Desktop):

```bash
kind create cluster
kubectl apply -f demo/broken-shop.yaml
wails dev
```

Kies namespace `shop` en zoek de rode randen. De fouten staan bovenin `demo/broken-shop.yaml` beschreven. Herstel ze met `kubectl` en kijk hoe de grafiek live bijwerkt.

## Volgende stappen

1. Schrijfacties (scale, rollout restart) met server-side dry-run → diff → bevestigen, en productie-contexten markeren
2. Logs streamen (xterm.js) en exec
3. Tijdlijn van events en rollouts per workload
4. Veldbeschrijvingen live uit het OpenAPI-schema van het cluster (werkt dan ook voor CRD's)
5. RBAC-verkenner ("wat mag deze ServiceAccount?") via `SelfSubjectAccessReview`
6. Jobs/CronJobs, HPA's, NetworkPolicies en EndpointSlices in de grafiek
