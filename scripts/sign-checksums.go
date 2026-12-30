//go:build ignore

// sign-checksums signs a release's SHA256SUMS file with the same Ed25519 key
// MyGo uses to sign update archives. The signature binds the checksums' digest
// to the release version, so installed apps can verify every install package
// before launching it.
//
// Usage:
//
//	MYGO_UPDATER_PRIVATE_KEY=... go run scripts/sign-checksums.go <version> <sums-file> <output-file>
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: sign-checksums <version> <sums-file> <output-file>")
		os.Exit(2)
	}
	version := strings.TrimPrefix(os.Args[1], "v")
	sums, err := os.ReadFile(os.Args[2])
	if err != nil {
		fail(err)
	}
	private, err := base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("MYGO_UPDATER_PRIVATE_KEY")))
	if err != nil || len(private) != ed25519.PrivateKeySize {
		fail(errors.New("MYGO_UPDATER_PRIVATE_KEY is not a base64 Ed25519 private key"))
	}
	digest := sha256.Sum256(sums)
	statement := fmt.Appendf(nil, "gogopdf-update-checksums\nversion %s\nsha256 %x\n", version, digest)
	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(private), statement))
	if err := os.WriteFile(os.Args[3], []byte(signature+"\n"), 0o644); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
