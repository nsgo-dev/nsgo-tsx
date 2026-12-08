//go:build js

package ota

import (
	"encoding/base64"
	"fmt"
	"io/fs"
	"syscall/js"
)

func blobKey(dir, name string) string {
	return "nsgo.ota:" + dir + ":" + name
}

func readBlob(dir, name string) ([]byte, error) {
	v := js.Global().Get("localStorage").Call("getItem", blobKey(dir, name))
	if v.IsNull() || v.IsUndefined() {
		return nil, fs.ErrNotExist
	}
	return base64.StdEncoding.DecodeString(v.String())
}

func writeBlobAtomic(dir, name string, data []byte) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("localStorage: %v", r)
		}
	}()
	js.Global().Get("localStorage").Call("setItem", blobKey(dir, name), base64.StdEncoding.EncodeToString(data))
	return nil
}

func removeBlob(dir, name string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("localStorage: %v", r)
		}
	}()
	js.Global().Get("localStorage").Call("removeItem", blobKey(dir, name))
	return nil
}
