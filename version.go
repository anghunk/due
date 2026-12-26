//go:build js || android

package main

import (
	_ "embed"
	"encoding/json"
)

//go:embed mygo.json
var configJSON []byte

var appVersion = func() string {
	var c struct{ Version string }
	if err := json.Unmarshal(configJSON, &c); err != nil {
		panic(err)
	}
	return c.Version
}()
