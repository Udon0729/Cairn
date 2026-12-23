package mcp

import (
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"os"
	"os/exec"
	"strings"
)

func (c *client) setup(op string) {
	const name = localName
	path := Take(os.Executable())
	switch op {
	case "json":
		fmt.Println(JSON(M{"mcpServers": M{name: M{"command": path, "args": A{}}}}))
	case "toml":
		fmt.Printf("[mcp_servers.%s]\ncommand = %s\nargs = []\n", name, JSON(path))
	case "register":
		registration := func() M {
			for _, v := range Arr(Decode(Take(exec.Command("codex", "mcp", "list", "--json").Output()))) {
				if Obj(v)["name"] == name {
					return Obj(v)
				}
			}
			return nil
		}
		entry := registration()
		if entry == nil {
			Must(exec.Command("codex", "mcp", "add", name, "--", path).Run())
			entry = registration()
		}
		transport := Obj(entry["transport"])
		Check(entry["enabled"] == true && transport["type"] == "stdio" && transport["command"] == path && len(Arr(transport["args"])) == 0, "Check the existing registration with codex mcp get cairn-local.")
		fmt.Println(name, "registered")
	case "check":
		Check(Obj(c.handle(M{"method": "initialize"})["serverInfo"])["name"] == name && len(c.schemas()) >= 21)
		for _, tool := range []string{"cairn_list", "cairn_migration_guide"} {
			r := c.handle(M{"method": "tools/call", "params": M{"name": tool, "arguments": M{}}})
			Check(r["isError"] != true)
			s := S(Obj(Arr(r["content"])[0]), "text")
			if tool == "cairn_list" {
				Check(Arr(Decode([]byte(s))) != nil)
			} else {
				Check(strings.Contains(s, "ops/verify-migration.py"))
			}
		}
		fmt.Println("Connected. MCP initialization, tool discovery, cairn_list and migration guide passed.")
	default:
		Fail(400, "Usage: cairn-mcp --setup register | check | json | toml")
	}
}
