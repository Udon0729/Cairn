package server

import (
	. "github.com/Udon0729/Cairn/internal/wire"
	"os"
	"strings"
)

// Saved revisions retain the original author even after a host is retired.
// Only hosts in the current allowlist receive sockets.
var labNameRE = re("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")

func labActor(name string) bool {
	return labNameRE.MatchString(name) && !one(name, "web agent local")
}

func readLabHosts(path string) []string {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	Must(err)
	var hosts []string
	seen := map[string]bool{}
	for _, host := range strings.Split(string(data), "\n") {
		if host == "" {
			continue
		}
		Check(labActor(host) && !seen[host], "Expected unique short hostnames in .local/lab-hosts")
		seen[host] = true
		hosts = append(hosts, host)
	}
	return hosts
}

func (a *app) configureLabs(hosts []string) {
	a.labs = hosts
	a.peers = M{}
	for _, name := range hosts {
		a.peers[name] = nil
	}
}
