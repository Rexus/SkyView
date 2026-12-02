package main

import "testing"

func TestLocalFolderListener(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		listener, err := listenHTTP(addr, true)
		if err != nil {
			t.Fatal(err)
		}
		listener.Close()
	}
	for _, addr := range []string{":0", "0.0.0.0:0", "[::]:0"} {
		if listener, err := listenHTTP(addr, true); err == nil {
			listener.Close()
			t.Fatalf("a non-loopback listener was permitted for project roots: %s", addr)
		}
	}
	listener, err := listenHTTP("0.0.0.0:0", false)
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
}
