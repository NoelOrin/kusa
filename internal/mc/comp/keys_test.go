package comp

import (
	"crypto/sha1"
	"encoding/hex"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

func TestMurmur2StreamMatchesFingerprintInArbitraryChunks(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	for size := 0; size <= 67; size++ {
		data := make([]byte, size)
		for i := range data {
			data[i] = byte(rng.Uint32())
		}
		want := Murmur2Fingerprint(data)
		stream := newMurmur2Stream(uint32(len(data)))
		for rest := data; len(rest) > 0; {
			n := int(rng.Uint32()%5) + 1
			if n > len(rest) {
				n = len(rest)
			}
			stream.Write(rest[:n])
			rest = rest[n:]
		}
		if got := stream.Sum(); got != want {
			t.Fatalf("size=%d 流式指纹 = %#x，期望 %#x", size, got, want)
		}
	}
}

func TestFingerprintFileMatchesInMemory(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 17))
	dir := t.TempDir()
	for _, size := range []int{0, 1, 3, 4, 7, 1023, 64*1024 + 5, 200*1024 + 1} {
		data := make([]byte, size)
		for i := range data {
			data[i] = byte(rng.Uint32())
		}
		path := filepath.Join(dir, "m.bin")
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		gotSHA1, gotMurmur, err := FingerprintFile(path)
		if err != nil {
			t.Fatalf("size=%d: %v", size, err)
		}
		sum := sha1.Sum(data)
		if gotSHA1 != hex.EncodeToString(sum[:]) || gotMurmur != Murmur2Fingerprint(data) {
			t.Fatalf("size=%d: got (%s, %#x)", size, gotSHA1, gotMurmur)
		}
	}
}
