package protocol

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	t.Setenv(TokenFileEnv, path)
	if _, err := LoadToken(); err == nil {
		t.Fatal("missing configured secret accepted")
	}
	for _, val := range []string{"", strings.Repeat("0", 64), strings.Repeat("!", 64), strings.Repeat("1", 65)} {
		if err := os.WriteFile(path, []byte(val), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadToken(); err == nil {
			t.Fatal("invalid secret accepted")
		}
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("AB", 32)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	token, err := LoadToken()
	if err != nil {
		t.Fatal(err)
	}
	for _, other := range []Token{token, {}, {1}} {
		var buf bytes.Buffer
		if err := other.Write(&buf); err != nil {
			t.Fatal(err)
		}
		if err := token.Verify(&buf); (err == nil) != (token == other) {
			t.Fatal("unexpected auth result", err)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadToken(); err == nil {
		t.Fatal("readable secret accepted")
	}
}
