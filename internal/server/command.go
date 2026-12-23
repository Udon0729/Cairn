package server

import (
	"crypto/rand"
	"fmt"
	. "github.com/Udon0729/Cairn/internal/wire"
	"io"
	"os"
	"os/exec"
	"strings"
)

func configure(dir string) {
	Must(os.MkdirAll(dir, 0700))
	status := Object(Decode(Take(exec.Command("tailscale", "status", "--json").Output())))
	self := Obj(status["Self"])
	user := S(Obj(Obj(status["User"])[JSON(self["UserID"])]), "LoginName")
	Check(user != "" && self["Online"] == true, "Tailscale login required")
	origin := "https://" + strings.TrimSuffix(S(self, "DNSName"), ".") + ":8446"
	secret := func() string { b := make([]byte, 32); Take(rand.Read(b)); return fmt.Sprintf("%x", b) }
	write := func(name, data string) {
		f := Take(os.OpenFile(dir+"/"+name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600))
		defer f.Close()
		Take(f.WriteString(data))
		Must(f.Sync())
	}
	write("config.json", JSON(M{"origin": origin, "user": user, "email": "author@papers.example.org", "password": secret()}))
	write("ce.env", fmt.Sprintf(`OVERLEAF_SITE_URL=%s
OVERLEAF_APP_NAME=Cairn
OVERLEAF_NAV_TITLE=Cairn
OVERLEAF_BEHIND_PROXY=true
OVERLEAF_SECURE_COOKIE=true
OVERLEAF_INVITE_TOKEN_SECRET=%s
OVERLEAF_MONGO_URL=mongodb://papers-mongo:27017/sharelatex?replicaSet=overleaf
OVERLEAF_REDIS_HOST=papers-redis
REDIS_HOST=papers-redis
REDIS_PORT=6379
V1_HISTORY_URL=http://127.0.0.1:3100/api
ENABLED_LINKED_FILE_TYPES=project_file,project_output_file
EMAIL_CONFIRMATION_DISABLED=true
ENABLE_CONVERSIONS=true
OVERLEAF_ALLOW_PUBLIC_ACCESS=false
OVERLEAF_ALLOW_ANONYMOUS_READ_AND_WRITE_SHARING=false
`, origin, secret()))
}

// Run starts the server or executes a maintenance command.
func Run(args []string) {
	dir := Home() + "/.local/share/papers"
	op := "serve"
	if len(args) > 0 {
		op = args[0]
	}
	if op == "credential" {
		credential(args[1:])
		return
	}
	if op == "configure" {
		configure(dir)
		return
	}
	cfg := Object(load(dir+"/config.json", nil))
	switch op {
	case "activate":
		token := capture(`activate\?token=([^&\s]+)`, string(Take(io.ReadAll(os.Stdin))))
		Check(token != "")
		c := newEditor(cfg)
		c.token("/login")
		c.request("/user/password/set", Merge(Pick(cfg, "email password"), M{"passwordResetToken": token}), true)
		c.auth()
		fmt.Println("CE login verified")
	case "recover":
		Check(len(args) == 3 && args[1] == "--fresh", "Usage: cairn-server recover --fresh ARCHIVE.zip")
		restore(dir, args[2], newEditor(cfg))
	case "serve":
		newApp(dir, cfg).serve()
	default:
		Fail(400, "Unknown command")
	}
}
