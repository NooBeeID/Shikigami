//go:build windows

package main

import "os"

const exeSuffix = ".exe"

// isExecutable: Windows tidak punya bit eksekusi; ekstensi .exe sudah cukup.
func isExecutable(st os.FileInfo) bool { return !st.IsDir() }
