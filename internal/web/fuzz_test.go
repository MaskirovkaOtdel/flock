package web

import "testing"

// FuzzCheckHandlers fuzzes Caddyfile handler validation and adaptation.
func FuzzCheckHandlers(f *testing.F) {
	f.Add("respond \"ok\"\n")
	f.Add("root * /srv\nfile_server\n")
	f.Add("reverse_proxy 127.0.0.1:8080\n")
	f.Add("handle /api/* {\n\treverse_proxy 127.0.0.1:3000\n}\n")
	f.Add("{\n")
	f.Add("}\n")
	f.Add("import snippets\n")
	f.Add("@x path /a/*\nrespond @x \"x\"\n")
	f.Add("")
	f.Fuzz(func(t *testing.T, handlers string) {
		s := Site{Name: "fuzz", Domain: "fuzz.test", Root: "/srv/fuzz", Handlers: handlers}
		_ = CheckHandlers(s, "flock.yml")
	})
}
