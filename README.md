# freya

```
   ╱╲       ███████╗██████╗ ███████╗██╗   ██╗ █████╗
  ╱ │╲      ██╔════╝██╔══██╗██╔════╝╚██╗ ██╔╝██╔══██╗
 ◀──┼─▶     █████╗  ██████╔╝█████╗   ╚████╔╝ ███████║
  ╲ │╱      ██╔══╝  ██╔══██╗██╔══╝    ╚██╔╝  ██╔══██║
   ╲╱       ██║     ██║  ██║███████╗   ██║   ██║  ██║
            ╚═╝     ╚═╝  ╚═╝╚══════╝   ╚═╝   ╚═╝  ╚═╝
            ᚠ  port-forward the whole realm
```

A terminal UI that scans your Kubernetes cluster for service ports, lets you
uncheck the ones you don't want, and forwards the rest at once. Tunnels
survive pod restarts: when a pod goes away, freya reconnects to a new one.

# Demo

<img width="1920" height="1200" alt="image" src="https://github.com/user-attachments/assets/1966f9ae-d279-4916-92db-84158ac68ed7" />

## Install

```sh
go install github.com/mateuszoleksy/freya@latest
```

or build from source:

```sh
go build -o freya . && ./freya
```

## Usage

```sh
freya                         # pick context → namespaces → services → forward
freya --context k3d-dev       # skip the context picker
freya -n default,monitoring   # skip the namespace picker (uses current context)
freya -A                      # scan every namespace
freya --kubeconfig ./kc.yaml
```

### Flow

1. **Context**: pick a context from your kubeconfig.
2. **Namespaces**: everything is checked except `kube-system`, `kube-public`
   and `kube-node-lease`.
3. **Services**: every TCP port of every service with a pod selector, all
   checked. Uncheck what you don't need, or press `e` to choose a local port.
4. **Forward**: a live dashboard showing each tunnel's status, target pod,
   reconnect count, and a log.

### Keys

| key | action |
| --- | --- |
| `↑↓` / `jk` | move |
| `space` | toggle |
| `a` | toggle all (respects the filter) |
| `/` | filter |
| `e` | edit the local port of the service under the cursor |
| `r` | rescan |
| `enter` | continue / start forwarding |
| `esc` | back |
| `q`, `ctrl+c` | quit (closes every tunnel) |

### Local ports

- A service port maps to the same local port: `5432 → localhost:5432`.
- Privileged ports (<1024) are shifted by 8000: `80 → 8080`, `443 → 8443`.
- If a port is taken, by another selected service or by something already
  running on your machine, freya uses the next free one up.
- Ports you set with `e` are pinned and never moved (marked `✎`).

### Reconnects

Each tunnel watches its pod. When the pod is deleted, or the connection drops,
freya resolves the service selector again and forwards to a new running pod,
backing off from 1s up to 30s while none is available.

## Notes

- Port-forwarding is TCP only, so UDP/SCTP ports are skipped. So are
  `ExternalName` services and services without a selector.
- Uses the WebSocket port-forward protocol and falls back to SPDY for older
  clusters, the same way `kubectl` does.
