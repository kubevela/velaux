# VelaUX

The KubeVela UI, as a **hub** beside the KubeVela on its cluster, or as the **Global Portal**: one sign-in and one view
over many hubs. The chart installs what the `velaux` and `velaux-portal` addons install, with the same names, so use
one or the other for each mode on a cluster: Helm refuses to take over objects an addon made.

Install into `vela-system`; the chart refuses any other namespace.

The chart is published with each VelaUX release, its version the release's without the `v` (VelaUX v1.12.0 is chart
1.12.0, installing the image `oamdev/velaux:v1.12.0`):

```shell
helm repo add kubevela https://kubevela.github.io/charts
helm repo update
```

From a VelaUX checkout, use `./charts/velaux` in place of `kubevela/velaux`.

## A hub

```shell
helm install velaux kubevela/velaux -n vela-system
```

## A Global Portal

```shell
helm install velaux-portal kubevela/velaux -n vela-system --set mode=portal --set publicURL=https://portal.example.com
```

A hub on another cluster joins it with a join token from the portal's **Manage Hubs** page, kept in a Secret in the
hub's `vela-system`:

```yaml
# hub-values.yaml
portal:
  url: https://portal.example.com
  hubName: eu-1
  hubURL: https://velaux-eu-1.example.com
  joinTokenSecret: portal-join
```

## A hub and a portal on one cluster

Two releases, joined with no admin step: the portal keeps a join token for the hub and the hub joins with it, each
serving https from a CA it makes for itself.

```shell
helm install velaux-portal kubevela/velaux -n vela-system --set mode=portal --set localHub=true
helm install velaux kubevela/velaux -n vela-system --set joinLocalPortal=true
```

Either order works: the hub starts at once and joins when the portal has written its token.

## Values

Each value is described in [values.yaml](values.yaml). They are named as the addons' parameters, so moving from an
addon to the chart is the same settings. Beyond the addons, the chart has:

| Value | Default | What |
| --- | --- | --- |
| `mode` | `hub` | `hub` or `portal`. |
| `image.repository`, `image.tag`, `image.pullPolicy` | `oamdev/velaux`, the appVersion, `IfNotPresent` | `repo` still prefixes a mirror. |
| `createStoreNamespace` | `true` | Make the kubeapi datastore's namespace; it is kept on uninstall. |
| `resources`, `nodeSelector`, `tolerations`, `affinity`, `podAnnotations`, `podLabels` | empty | The server's pod. |

With `domain`, the chart makes an Ingress of class `gatewayDriver`, with TLS from `secretName` whatever the class.

## Tests

`go test ./pkg/chart/` checks the chart. `make test-chart-parity` renders it beside the addons from a
`kubevela/catalog` checkout (`VELAUX_ADDONS_DIR`, default `../catalog/addons`) and fails on any difference in what
they install.
