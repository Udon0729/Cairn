package server

import (
	. "github.com/Udon0729/Cairn/internal/wire"
	"testing"
)

func TestLabConfiguration(t *testing.T) {
	path := t.TempDir() + "/lab-hosts"
	a := fixture(t, nil)
	a.configureLabs(readLabHosts(path))
	require(t, len(a.peers) == 0)
	rejects(t, func() { a.explore(M{"op": "board"}, "lab-a") })
	for _, bad := range []string{"web", "agent", "local", "../lab", "-o", "a\na", "x y", "a.b", "lab-a\r"} {
		Store(path, []byte(bad))
		rejects(t, func() { readLabHosts(path) })
	}
	Store(path, []byte("gpu-3\n\ncompute\n"))
	a.configureLabs(readLabHosts(path))
	require(t, len(a.peers) == 2 && Has(a.peers, "gpu-3") && Has(a.peers, "compute"))
	require(t, a.agent("compute") != nil)
	rejects(t, func() { a.explore(M{"op": "board"}, "lab-a") })
}
