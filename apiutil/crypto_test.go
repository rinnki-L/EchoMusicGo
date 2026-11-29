package apiutil

import (
	"encoding/hex"
	"testing"
)

// 固定向量逐字摘自 crypto.rs:391-515 与 protocol.rs:142-149。
func TestCryptoFixedVectors(t *testing.T) {
	t.Run("h5_rsa fixed nonzero padding", func(t *testing.T) {
		var padding [128]byte
		for i := range padding {
			padding[i] = 7
		}
		got, err := h5RSA([]byte(`{"clienttime":"1700000000123","key":"0123456789abcdef"}`), padding)
		if err != nil {
			t.Fatal(err)
		}
		want := "0bffcd21ccea74546c90382959543fef6852fcff4c8055c86ff2909b257c174e1ed03212bd5bb235904b0ba46a9734568fe0ec55494cc2ef3938c86462942e88b1ae89222bd60631c1a66f7a1d3bb5fb32caf069a07ed0bfdc56ec665ce621bf38e51f714b3a22049c3c096379964bf59db5601d35a34ce6dcb0365ece49d878"
		if got != want {
			t.Fatalf("h5RSA = %q\nwant %q", got, want)
		}
		if _, err := h5RSA(make([]byte, 118), padding); err == nil {
			t.Fatal("h5RSA oversized input must fail")
		}
	})

	t.Run("aes256_hex vector", func(t *testing.T) {
		seed := "0123456789abcdef"
		key := md5Hex([]byte(seed))
		plaintext := []byte(`{"token":"fixture-token","page":1,"page_size":30,"rank_type":2,"busi_type":"concept","get_type":3}`)
		got, err := Aes256Hex(plaintext, []byte(key), []byte(key[16:]))
		if err != nil {
			t.Fatal(err)
		}
		want := "ca246c02b0cc7493b06b6f9afc465c072fc5b0a3483fc19b91da3b90da9ce4986c71d1f9f7ed19fc8be2ea5012ecb1fa4eb2ab7b04a03be23f1010da0fb4eaf00ab7939f8a2cca67f55c9e718d891407b647dc936f59f23871618bb44bd881079012267e2c6b91863d3c75ca7355c148"
		if got != want {
			t.Fatalf("Aes256Hex = %q\nwant %q", got, want)
		}
	})

	t.Run("raw rsa portrait", func(t *testing.T) {
		plain := []byte(`{"token":"fixture-token","clienttime":1700000000}`)
		got, err := UserPortrait(plain)
		if err != nil {
			t.Fatal(err)
		}
		want := "391DA68766706121FCEF98FC5B285AAB4F78499BDE78FE1FADBF48D38B80C7D1F07481588D604727BC8CF4ADA90237BDD153C19E4402C686EB23A4FA89F33259AE192426B5DDDB0D95EFA43C0B28B4EEAE84C1026B257900F685F5BA7E9A1F44279FA63D7227B82AEB60E4EB67700DD5210E5DD5C8EC6BA7A6CC4C5ECB286475"
		if got != want {
			t.Fatalf("UserPortrait = %q\nwant %q", got, want)
		}
		if _, err := UserPortrait(make([]byte, 129)); err == nil {
			t.Fatal("oversized portrait must fail")
		}
	})

	t.Run("proof envelope", func(t *testing.T) {
		pk, ciphertext, err := parameterEnvelopeWithSeed(map[string]any{"code": "123456"}, "0123456789abcdef", 0, false)
		if err != nil {
			t.Fatal(err)
		}
		wantPK := "8f00be7ef062ab4a56be2cce9177273c52ff9c37cd2534deb222cffd3f9d024425e520fef4fde78d48a6661f1814e13ecbb1dce7937417ae356fa21d097e11dd1a9f55b28f94715f9df841a2e8b0413974f157a1c64fc9e7c7c611d4dda8b37e58d27fc7266df185b68b2a2fbcc1e1c2b46242a68409d63d8879772bf7bb4735"
		if pk != wantPK {
			t.Fatalf("proof pk = %q\nwant %q", pk, wantPK)
		}
		wantCipher := "f6b8a061ddc6d8b1abb7222ae9d44b489e9f3f405c5a336864661bf8af172a65"
		if ciphertext != wantCipher {
			t.Fatalf("proof ciphertext = %q, want %q", ciphertext, wantCipher)
		}
	})

	t.Run("refresh and decrypt", func(t *testing.T) {
		got, err := Aes256Hex([]byte(`{"clienttime":1700000000,"token":"fixture-token"}`),
			[]byte("c24f74ca2820225badc01946dba4fdf7"), []byte("adc01946dba4fdf7"))
		if err != nil {
			t.Fatal(err)
		}
		want := "8cf37af717d09934ee6ed8faea07ba7163e8b1a89d82e00c04249d4c4acbf7587d71b52fd7df3c4751bc5e5f1854f45a9104f198a855ff8ad71c7ef46aac7c02"
		if got != want {
			t.Fatalf("refresh aes = %q\nwant %q", got, want)
		}
		got, err = Aes256Hex([]byte("fixture-t1|1700000000123"),
			[]byte("5e4ef500e9597fe004bd09a46d8add98"), []byte("04bd09a46d8add98"))
		if err != nil {
			t.Fatal(err)
		}
		want = "54109b3de6f4ef96c75ee57eddfa19068e695b6a1d1edaa432cff9eaaf6f4d3d"
		if got != want {
			t.Fatalf("t1 aes = %q, want %q", got, want)
		}
		plain, err := DecryptCredentials("f6b8a061ddc6d8b1abb7222ae9d44b489e9f3f405c5a336864661bf8af172a65", "0123456789abcdef")
		if err != nil {
			t.Fatal(err)
		}
		if string(plain) != `{"code":"123456"}` {
			t.Fatalf("decrypt = %q", plain)
		}
		for _, bad := range []string{"00", "not-hex"} {
			if _, err := DecryptCredentials(bad, "0123456789abcdef"); err == nil {
				t.Fatalf("DecryptCredentials(%q) must fail", bad)
			}
		}
	})
}

func TestPlaylistEnvelopeVectors(t *testing.T) {
	env, err := PlaylistEnvelopeWithSeed(map[string]any{"listid": 123, "type": 0}, 123, "fixture-token", "A1b2C3")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := hex.EncodeToString(env.Body), "93a42d45891d448c849f3ab521eae7c6b837287d88d8bbe2426c07329c0278fb"; got != want {
		t.Fatalf("body = %q, want %q", got, want)
	}
	if got, want := string(env.Base64Body()), "k6QtRYkdRIyEnzq1Iernxrg3KH2I2LviQmwHMpwCePs="; got != want {
		t.Fatalf("base64 body = %q, want %q", got, want)
	}
	plain, err := env.Decrypt(env.Body)
	if err != nil || string(plain) != `{"listid":123,"type":0}` {
		t.Fatalf("decrypt = %q, err=%v", plain, err)
	}
	if len(env.Portrait) != 256 {
		t.Fatalf("portrait hex len = %d, want 256", len(env.Portrait))
	}
	if _, err := env.Decrypt([]byte(`{"status":0}`)); err == nil {
		t.Fatal("invalid ciphertext must fail")
	}
}

func TestCryptoSeedsAreRandom(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 16; i++ {
		env, err := NewRegistrationEnvelope(map[string]any{"device": "fixture"})
		if err != nil {
			t.Fatal(err)
		}
		if len(env.Seed) != 6 {
			t.Fatalf("seed len = %d", len(env.Seed))
		}
		for _, c := range env.Seed {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z') {
				t.Fatalf("registration seed contains %q", c)
			}
		}
		if seen[env.Seed] {
			t.Fatalf("duplicate seed %q", env.Seed)
		}
		seen[env.Seed] = true
		plain, err := env.Decrypt(env.Body)
		if err != nil || string(plain) != `{"device":"fixture"}` {
			t.Fatalf("roundtrip = %q, err=%v", plain, err)
		}
	}
	// 8 字节 seed 的 hex 信封两次生成必须不同（crypto.rs:409-412）。
	apk, _, err := H5ParameterEnvelope([]byte("{}"), 1700000000123)
	if err != nil {
		t.Fatal(err)
	}
	bpk, _, err := H5ParameterEnvelope([]byte("{}"), 1700000000123)
	if err != nil {
		t.Fatal(err)
	}
	if len(apk) != 256 || apk == bpk {
		t.Fatalf("H5 envelope not fresh/fixed-width: len=%d", len(apk))
	}
}
