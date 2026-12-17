// hlkeyfix repairs a malformed Ed25519 private key in a go2rtc/hlvideo config.
// HomeLink 0.7.19 writes 64 random-looking bytes whose public half does not
// match the seed. Go's ed25519.Sign then produces a signature that can never
// verify, so HomeKit Pair-Setup M6 fails on iPhone. Replace it with the
// canonical seed||public key derived from the first 32 bytes.
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"time"
)

var re = regexp.MustCompile(`(?m)^(\s*device_private:\s*['"]?)([0-9a-fA-F]{128})(['"]?)\s*$`)

func main() {
	if len(os.Args) != 2 {
		fmt.Println("usage: hlkeyfix <video-xxx.yaml>")
		os.Exit(2)
	}
	path := os.Args[1]
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Println(time.Now().Format("2006-01-02 15:04:05"), "read error:", err)
		os.Exit(1)
	}
	m := re.FindSubmatchIndex(b)
	if m == nil {
		fmt.Println(time.Now().Format("2006-01-02 15:04:05"), path, "no 128-hex device_private found (nothing to do)")
		return
	}
	val := b[m[4]:m[5]]
	old, err := hex.DecodeString(string(val))
	if err != nil || len(old) != ed25519.PrivateKeySize {
		fmt.Println(time.Now().Format("2006-01-02 15:04:05"), "bad hex:", err)
		os.Exit(1)
	}
	derived := ed25519.NewKeyFromSeed(old[:ed25519.SeedSize])
	if string(derived[32:]) == string(old[32:]) {
		fmt.Println(time.Now().Format("2006-01-02 15:04:05"), path, "key already valid")
		return
	}
	fixed := append([]byte(nil), old[:32]...)
	fixed = append(fixed, derived[32:]...)
	newHex := []byte(hex.EncodeToString(fixed))
	var out []byte
	out = append(out, b[:m[4]]...)
	out = append(out, newHex...)
	out = append(out, b[m[5]:]...)
	if err := os.WriteFile(path, out, 0600); err != nil {
		fmt.Println(time.Now().Format("2006-01-02 15:04:05"), "write error:", err)
		os.Exit(1)
	}
	fmt.Println(time.Now().Format("2006-01-02 15:04:05"), path, "fixed device_private; new public:", hex.EncodeToString(derived[32:]))
}
