module example.org/kaiju_activation_watch

go 1.27.0

require kaijuengine.com v0.0.0
replace kaijuengine.com => ../../../../src

require (
	github.com/tetratelabs/wazero v1.12.0
	golang.org/x/image v0.30.0
	golang.org/x/mod v0.41.0
	golang.org/x/net v0.59.0
	golang.org/x/sys v0.48.0
	golang.org/x/text v0.42.0
	golang.org/x/tools v0.50.0
)

require golang.org/x/sync v0.23.0 // indirect
