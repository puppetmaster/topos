// Application de bureau (Wails, cgo) : module à part pour que le module principal,
// ses tests et sa CI ne dépendent ni de Wails ni de WebKitGTK.
module github.com/puppetmaster/topos/desktop

go 1.27.5

require (
	github.com/puppetmaster/topos v0.0.0
	github.com/wailsapp/wails/v3 v3.1.0
)

require (
	github.com/coder/websocket v1.8.14 // indirect
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	github.com/yuin/goldmark v1.8.7 // indirect
	golang.org/x/crypto v0.60.0 // indirect
	golang.org/x/image v0.48.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/term v0.48.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/puppetmaster/topos => ../
