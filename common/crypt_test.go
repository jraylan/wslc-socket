package common

import "testing"

func TestSha256Hex(t *testing.T) {
	cases := map[string]string{
		"":    "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
		"abc": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	}
	for in, want := range cases {
		if got := Sha256Hex(in); got != want {
			t.Errorf("Sha256Hex(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestSha256HexIsStable(t *testing.T) {
	first, second := Sha256Hex("web"), Sha256Hex("web")
	if first != second {
		t.Fatal("same input produced different hashes")
	}
	if first == Sha256Hex("web2") {
		t.Fatal("different inputs produced the same hash")
	}
}
