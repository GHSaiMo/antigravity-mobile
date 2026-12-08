package e2ee

import (
	"bytes"
	"net/http"
	"testing"
)

func BenchmarkE2EEHotPath(b *testing.B) {
	key, err := RandomBytes(KeySize)
	if err != nil {
		b.Fatalf("RandomBytes: %v", err)
	}
	gcm, err := NewAEAD(key)
	if err != nil {
		b.Fatalf("NewAEAD: %v", err)
	}
	aad := FrameAAD("dev_bench_e2ee", "s2c")
	payload4K := bytes.Repeat([]byte(`{"cascadeId":"c-1","status":"RUNNING","text":"hello world"},`), 72) // ~4 KiB
	payload16K := bytes.Repeat([]byte(`{"cascadeId":"c-1","status":"RUNNING","summary":"bench payload"},`), 256) // ~16 KiB
	headers := map[string]string{"Content-Type": "application/json"}

	b.Run("PooledInPlace_EncryptDecrypt_4KB", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload4K)))
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			enc, rel, err := EncryptWithAEADPooled(gcm, payload4K, aad)
			if err != nil {
				b.Fatal(err)
			}
			plain, err := DecryptWithAEADInPlace(gcm, enc, aad)
			if err != nil || len(plain) != len(payload4K) {
				rel()
				b.Fatalf("decrypt failed: err=%v len=%d", err, len(plain))
			}
			rel()
		}
	})

	b.Run("LegacyAlloc_EncryptDecrypt_4KB", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload4K)))
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			enc, err := Encrypt(key, payload4K, aad)
			if err != nil {
				b.Fatal(err)
			}
			plain, err := Decrypt(key, enc, aad)
			if err != nil || len(plain) != len(payload4K) {
				b.Fatalf("decrypt failed: err=%v len=%d", err, len(plain))
			}
		}
	})

	b.Run("BinaryHTTPResponsePooled_16KB_Flate", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload16K)))
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			enc, rel, err := encodeAndEncryptBinaryHTTPResponsePooled(gcm, aad, http.StatusOK, headers, payload16K, true)
			if err != nil {
				b.Fatal(err)
			}
			if len(enc) == 0 {
				rel()
				b.Fatal("empty response")
			}
			rel()
		}
	})

	b.Run("BinaryHTTPResponsePooled_16KB_Raw", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload16K)))
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			enc, rel, err := encodeAndEncryptBinaryHTTPResponsePooled(gcm, aad, http.StatusOK, headers, payload16K, false)
			if err != nil {
				b.Fatal(err)
			}
			if len(enc) == 0 {
				rel()
				b.Fatal("empty response")
			}
			rel()
		}
	})
}
