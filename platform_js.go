package main

import (
	"errors"
	"syscall/js"
)

func bridge(op string, args ...any) (string, error) {
	ch := make(chan [2]string, 1)
	cb := js.FuncOf(func(_ js.Value, v []js.Value) any { ch <- [2]string{v[0].String(), v[1].String()}; return nil })
	defer cb.Release()
	js.Global().Call("dueCall", append([]any{cb, op}, args...)...)
	r := <-ch
	if r[1] != "" {
		return "", errors.New(r[1])
	}
	return r[0], nil
}
func today() string { return js.Global().Call("dueDay").String() }
func online() bool  { return js.Global().Get("navigator").Get("onLine").Bool() }
func setup() {
	foreground = !js.Global().Get("document").Get("hidden").Bool()
	js.Global().Call("addEventListener", "beforeunload", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if writing || dirty != nil && dirty() {
			args[0].Call("preventDefault")
			args[0].Set("returnValue", "")
		}
		return nil
	}))

	for k, fn := range map[string]func([]js.Value){"dueRefresh": func(_ []js.Value) { refresh() }, "dueFailure": func(v []js.Value) { notice.Set(v[0].String()) }, "dueActive": func(v []js.Value) { active(v[0].Bool()) }} {
		js.Global().Set(k, js.FuncOf(func(_ js.Value, v []js.Value) any { ctx.Post(func() { fn(v) }); return nil }))
	}
}
func secret(id string, b []byte) []byte { return nil }

func updatePanel() {}

func launcherIcons() {}
