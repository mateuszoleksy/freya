# freya

ᚠ *port-forward the whole realm.*

A terminal UI that finds every service port in your Kubernetes cluster and
forwards the ones you pick, all at once. Tunnels survive pod restarts.

![freya demo](docs/demo.gif)

## Install

```sh
go install github.com/mateuszoleksy/freya@latest
```

## Usage

```sh
freya                         # pick context → namespaces → services → forward
freya --context k3d-dev       # skip the context picker
freya -n default,monitoring   # skip the namespace picker
freya -A                      # scan every namespace
freya --kubeconfig ./kc.yaml
freya --no-anim               # keep the banner still (slow SSH links)
```

| key | action |
| --- | --- |
| `↑↓` `jk` | move |
| `space` / `a` | toggle one / all (respects the filter) |
| `/` | filter |
| `e` | set the local port for the service under the cursor |
| `r` | rescan (keeps your choices) |
| `enter` / `esc` | next / back |
| `q` | quit and close every tunnel |

## How it works

- **Everything is checked by default**, except the `kube-*` system namespaces.
  Each service shows its ready/running pods, so dead ones stand out before
  you forward.
- **Local ports** match the service port; ports below 1024 move up by 8000
  (`80 → 8080`). Busy ports bump to the next free one. Ports set with `e` are
  never moved.
- **Reconnects**: each tunnel watches its pod and moves to a new one when it
  goes away, backing off from 1s to 30s. A tunnel whose local port is taken
  by another program is marked failed instead of retrying.
- **The bridge** in the banner shows health: one light per active tunnel,
  amber while reconnecting, dark when nothing is up.
- TCP only: UDP/SCTP ports, `ExternalName` services and services without a
  selector are skipped. Uses WebSocket port-forwarding with a SPDY fallback,
  like `kubectl`.
