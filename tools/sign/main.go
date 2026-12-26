// Command sign creates Ed25519 keys and signs release archives.
//
//	sign genkey private.key     -> writes the private key, prints the public key
//	sign file private.key f.zip -> writes f.zip.sig (base64 signature)
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("usage: sign genkey <private.key> | sign file <private.key> <archive>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "genkey":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		check(err)
		check(os.WriteFile(os.Args[2], []byte(base64.StdEncoding.EncodeToString(priv)+"\n"), 0o600))
		fmt.Println("public key:", base64.StdEncoding.EncodeToString(pub))
	case "file":
		if len(os.Args) != 4 {
			fmt.Println("usage: sign file <private.key> <archive>")
			os.Exit(2)
		}
		raw, err := os.ReadFile(os.Args[2])
		check(err)
		priv, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		check(err)
		data, err := os.ReadFile(os.Args[3])
		check(err)
		sig := ed25519.Sign(ed25519.PrivateKey(priv), data)
		check(os.WriteFile(os.Args[3]+".sig", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0o644))
		fmt.Println("wrote", os.Args[3]+".sig")
	default:
		os.Exit(2)
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
