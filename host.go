//go:build !js && !android

// The MyGo CLI resolves package metadata on the build host before selecting
// the target toolchain. There is intentionally no desktop database.
package main

import "fmt"

func main() { fmt.Println("请使用 ./build.sh web 或 ./build.sh android 构建 Due。") }
