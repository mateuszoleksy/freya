// Package ports picks local ports for tunnels.
package ports

import (
	"net"
	"strconv"
)

// Preferred maps a remote port to the local port freya tries first.
// Privileged ports (<1024) need root to bind, so they are shifted by 8000:
// 80 -> 8080, 443 -> 8443, 22 -> 8022.
func Preferred(remote int) int {
	if remote < 1024 {
		return remote + 8000
	}
	return remote
}

// Request is one tunnel's wish for a local port.
type Request struct {
	Want   int
	Pinned bool // chosen by the user: kept as-is, never moved
}

// Assign gives every request a distinct local port. Pinned requests are
// reserved first; the rest take their wanted port, or the next one up that
// is neither taken by another request nor in use on this machine.
func Assign(reqs []Request, isFree func(int) bool) []int {
	out := make([]int, len(reqs))
	used := map[int]bool{}
	for i, r := range reqs {
		if r.Pinned {
			out[i] = r.Want
			used[r.Want] = true
		}
	}
	for i, r := range reqs {
		if r.Pinned {
			continue
		}
		p := r.Want
		for p <= 65535 && (used[p] || !isFree(p)) {
			p++
		}
		if p > 65535 { // exhausted upward: fall back to anything free
			p = 1024
			for used[p] || !isFree(p) {
				p++
			}
		}
		out[i] = p
		used[p] = true
	}
	return out
}

// IsFree reports whether a TCP port can be bound on localhost right now.
func IsFree(port int) bool {
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}
