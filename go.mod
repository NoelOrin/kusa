// kusa 的 Go 依赖图；用 `go mod tidy` 保持 go.sum 同步。

module github.com/NoelOrin/kusa

go 1.27.3

require (
	github.com/egoist/mygo v0.10.0
	github.com/lobehub/lobe-mygo v0.0.0-20261204063053-301314e86855
	github.com/pelletier/go-toml/v2 v2.4.3
	golang.org/x/sys v0.49.0
)

require (
	github.com/ebitengine/purego v0.11.1 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	golang.org/x/image v0.46.0 // indirect
	golang.org/x/net v0.60.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)
