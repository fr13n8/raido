package protocol

import (
	"bytes"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
)

// Token is sent only inside the authenticated TLS session. The all-zero
// value represents explicitly unconfigured registration on both sides.
type Token [32]byte

const TokenFileEnv = "RAIDO_AGENT_TOKEN_FILE"

func LoadToken() (Token, error) {
	path, ok := os.LookupEnv(TokenFileEnv)
	if !ok {
		return Token{}, nil
	}
	if path == "" {
		return Token{}, fmt.Errorf("%s is set but empty", TokenFileEnv)
	}
	f, err := os.Open(path)
	if err != nil {
		return Token{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Token{}, err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return Token{}, errors.New("agent token must be an owner-only regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, 128))
	if err != nil {
		return Token{}, err
	}
	data = bytes.TrimSpace(data)
	var token Token
	if len(data) != hex.EncodedLen(len(token)) || info.Size() >= 128 {
		return Token{}, errors.New("expected 64 hex digits in agent token file")
	}
	if _, err := hex.Decode(token[:], data); err != nil || token == (Token{}) {
		return Token{}, errors.New("invalid agent token")
	}
	return token, nil
}

func (token Token) Write(w io.Writer) error { return write(w, token[:]) }

func (token Token) Verify(r io.Reader) error {
	var got Token
	if _, err := io.ReadFull(r, got[:]); err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(got[:], token[:]) != 1 {
		return errors.New("agent authentication failed")
	}
	return nil
}
