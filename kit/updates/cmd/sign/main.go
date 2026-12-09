// Command sign is the publishing tool of the updates: it signs update.json with an Ed25519 key, or makes a
// key pair (specs/app/updates, 19-20). The private key is read only from a file or from the environment
// variable ZEN_UPDATE_KEY, never from a flag value.
//
//	go run ./kit/updates/cmd/sign -keygen <dir>
//	go run ./kit/updates/cmd/sign -key-file <path> update.json    (writes update.json.sig)
//	ZEN_UPDATE_KEY=<base64> go run ./kit/updates/cmd/sign update.json
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const keyEnv = "ZEN_UPDATE_KEY"

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if getenv == nil {
		getenv = os.Getenv
	}
	fs := flag.NewFlagSet("sign", flag.ContinueOnError)
	fs.SetOutput(stderr)
	keygen := fs.String("keygen", "", "make a key pair in this `dir` (update-key.private and update-key.public)")
	keyFile := fs.String("key-file", "", "read the private key from this `file`")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *keygen != "" {
		return generate(*keygen, stdout, stderr)
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(stderr, "usage: sign [-key-file <path>] update.json   (or set %s)\n       sign -keygen <dir>\n", keyEnv)
		return 2
	}
	priv, err := loadKey(*keyFile, getenv)
	if err != nil {
		fmt.Fprintf(stderr, "sign: %v\n", err)
		return 1
	}
	data, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "sign: %v\n", err)
		return 1
	}
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, data)) + "\n"
	if err := os.WriteFile(fs.Arg(0)+".sig", []byte(sig), 0o644); err != nil {
		fmt.Fprintf(stderr, "sign: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "signed %s\n", fs.Arg(0))
	return 0
}

// readKey takes the private key from the file, or else from the environment.
func loadKey(file string, getenv func(string) string) (ed25519.PrivateKey, error) {
	var text string
	switch {
	case file != "":
		info, err := os.Stat(file)
		if err != nil {
			return nil, err
		}
		if info.Mode().Perm()&0o077 != 0 {
			return nil, fmt.Errorf("%s can be read by others; run chmod 600 on it", file)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		text = string(b)
	case getenv(keyEnv) != "":
		text = getenv(keyEnv)
	default:
		return nil, fmt.Errorf("no key: use -key-file <path> or set %s", keyEnv)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("the key is not a base64 Ed25519 private key")
	}
	return ed25519.PrivateKey(raw), nil
}

func generate(dir string, stdout, stderr io.Writer) int {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintf(stderr, "sign: %v\n", err)
		return 1
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fmt.Fprintf(stderr, "sign: %v\n", err)
		return 1
	}
	privPath, pubPath := filepath.Join(dir, "update-key.private"), filepath.Join(dir, "update-key.public")
	if err := os.WriteFile(privPath, []byte(base64.StdEncoding.EncodeToString(priv)+"\n"), 0o600); err != nil {
		fmt.Fprintf(stderr, "sign: %v\n", err)
		return 1
	}
	if err := os.WriteFile(pubPath, []byte(base64.StdEncoding.EncodeToString(pub)+"\n"), 0o644); err != nil {
		fmt.Fprintf(stderr, "sign: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote %s and %s.\nAdd the public key (one line) to build/update-keys.txt and keep the private key as the repository secret %s.\n", pubPath, privPath, keyEnv)
	return 0
}
