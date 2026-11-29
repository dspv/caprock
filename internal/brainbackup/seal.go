package brainbackup

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/dspv/caprock/internal/store"
)

// A backup file, as it is uploaded and as the server keeps it:
//
//	offset  size  field
//	0       4     magic "CPBB"
//	4       1     format version, 1
//	5       1     algorithm, 1 = XChaCha20-Poly1305 over gzip'd JSON
//	6       24    nonce, random
//	30      ...   ciphertext and its 16-byte tag
//
// The first 30 bytes and the account id are the additional data, so a
// file moved to another account, or a header changed, fails to open.
// The plaintext is a store.BrainSnapshot as JSON, gzip'd.
const (
	magic      = "CPBB"
	version    = 1
	algXChaCha = 1
	headerLen  = 4 + 1 + 1 + chacha20poly1305.NonceSizeX
)

// MaxPlain bounds what one backup opens to, so a hostile file cannot
// inflate without end.
const MaxPlain = 256 << 20

// ErrOpen is a backup that does not open with this key: a different key, or
// a file that was changed.
var ErrOpen = errors.New("this backup does not open with that recovery key, or it was changed")

// ErrFormat is a file that is not a backup this Caprock reads.
var ErrFormat = errors.New("not a 2nd Brain backup this Caprock can read")

// Seal compresses and encrypts a brain export for one key.
func Seal(d Derived, ex store.BrainSnapshot) ([]byte, error) {
	plain, err := json.Marshal(ex)
	if err != nil {
		return nil, err
	}
	var z bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
	if _, err := gz.Write(plain); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	aead, err := chacha20poly1305.NewX(d.enc[:])
	if err != nil {
		return nil, err
	}
	out := make([]byte, headerLen, headerLen+z.Len()+aead.Overhead())
	copy(out, magic)
	out[4], out[5] = version, algXChaCha
	if _, err := rand.Read(out[6:headerLen]); err != nil {
		return nil, err
	}
	return aead.Seal(out, out[6:headerLen], z.Bytes(), ad(out[:headerLen], d.Account)), nil
}

func ad(header []byte, account string) []byte {
	return append(append([]byte{}, header...), account...)
}

// Open decrypts and reads a backup file.
func Open(d Derived, file []byte) (store.BrainSnapshot, error) {
	var ex store.BrainSnapshot
	if len(file) < headerLen+chacha20poly1305.Overhead || string(file[:4]) != magic {
		return ex, ErrFormat
	}
	if file[4] != version || file[5] != algXChaCha {
		return ex, fmt.Errorf("%w (version %d, algorithm %d)", ErrFormat, file[4], file[5])
	}
	aead, err := chacha20poly1305.NewX(d.enc[:])
	if err != nil {
		return ex, err
	}
	z, err := aead.Open(nil, file[6:headerLen], file[headerLen:], ad(file[:headerLen], d.Account))
	if err != nil {
		return ex, ErrOpen
	}
	gz, err := gzip.NewReader(bytes.NewReader(z))
	if err != nil {
		return ex, ErrFormat
	}
	plain, err := io.ReadAll(io.LimitReader(gz, MaxPlain+1))
	if err != nil {
		return ex, ErrFormat
	}
	if len(plain) > MaxPlain {
		return ex, fmt.Errorf("%w: larger than %d MB opened", ErrFormat, MaxPlain>>20)
	}
	if err := json.Unmarshal(plain, &ex); err != nil {
		return ex, ErrFormat
	}
	if ex.Format > store.BrainSnapshotFormat {
		return ex, store.ErrBrainSnapshotFormat
	}
	return ex, nil
}
