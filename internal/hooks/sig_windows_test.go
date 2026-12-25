//go:build windows

package hooks

import "os"

func syscallZero() os.Signal { return os.Kill }
