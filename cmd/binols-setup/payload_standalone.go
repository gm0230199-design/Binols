//go:build windows && standalone

package main

import _ "embed"

//go:embed payload.zip
var embeddedPayloadZip []byte
