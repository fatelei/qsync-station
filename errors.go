package main

import "errors"

var (
	ErrNotConnected = errors.New("webdav client is not connected")
)
