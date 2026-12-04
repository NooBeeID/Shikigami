// Command sshtestd menjalankan server SSH uji untuk demo/uji manual:
//
//	sshtestd -authorized-key id.pub -port 2222 -home C:\tmp\fakehome
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/NooBeeID/shikigami/internal/remote/sshtest"
)

func main() {
	keyFile := flag.String("authorized-key", "", "berkas public key (satu baris authorized_keys)")
	port := flag.Int("port", 0, "port (0 = acak)")
	home := flag.String("home", "", "HOME/USERPROFILE untuk perintah (default: tidak diubah)")
	data := flag.String("data-dir", "", "SHIKIGAMI_DATA_DIR untuk perintah")
	flag.Parse()
	b, err := os.ReadFile(*keyFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var env []string
	if *home != "" {
		abs, _ := filepath.Abs(*home)
		env = append(env, "HOME="+abs, "USERPROFILE="+abs)
	}
	if *data != "" {
		abs, _ := filepath.Abs(*data)
		env = append(env, "SHIKIGAMI_DATA_DIR="+abs)
	}
	s, err := sshtest.Start(*port, string(b), env)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("sshtestd mendengarkan di", s.Addr)
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	<-c
	s.Close()
}
