//go:build !windows

package main

import "os"

const exeSuffix = ""

// isExecutable melaporkan apakah berkas punya bit eksekusi.
func isExecutable(st os.FileInfo) bool { return st.Mode().Perm()&0o111 != 0 }
