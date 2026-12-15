package gnomultisig

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

func fixtureIdentity(t *testing.T) string {
	t.Helper()
	a, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	b, _ := hex.DecodeString("02c6047f9441ed7d6d3045406e95c07cd85c778e4b8cef3ca7abac09b95c709ee5")
	return fmt.Sprintf(`{"@type":"/tm.PubKeyMultisig","threshold":"2","pubkeys":[{"@type":"/tm.PubKeySecp256k1","value":"%s"},{"@type":"/tm.PubKeySecp256k1","value":"%s"}]}`, base64.StdEncoding.EncodeToString(a), base64.StdEncoding.EncodeToString(b))
}

func TestNativeIdentityGolden(t *testing.T) {
	pk, err := Parse(fixtureIdentity(t))
	if err != nil {
		t.Fatal(err)
	}
	if got := pk.Address().String(); got != "g14sngp6hjx9jchqk4pmkqrkesdklhwpd43q5vur" {
		t.Fatal(got)
	}
	for i, expected := range []string{"g1w508d6qejxtdg4y5r3zarvary0c5xw7kfptewu", "g1q6hag67dl53wl99vzg42z8eyzfz2xlkvrl6lhg"} {
		if got := pk.PubKeys[i].Address().String(); got != expected {
			t.Fatal(got)
		}
	}
	if CanonicalOrder(pk) {
		t.Fatal("fixture is intentionally unsorted")
	}
	j, err := JSON(pk)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(j); err != nil {
		t.Fatal(err)
	}
	t.Logf("native preimage: %x", pk.Bytes())
}

func TestIdentityRejectsAmbiguity(t *testing.T) {
	valid := fixtureIdentity(t)
	for _, raw := range []string{
		strings.Replace(valid, `"threshold":"2"`, `"threshold":"0"`, 1),
		strings.Replace(valid, `"threshold":"2"`, `"threshold":"3"`, 1),
		strings.Replace(valid, `"threshold":"2"`, `"threshold":"-1"`, 1),
		strings.Replace(valid, `"threshold":"2"`, `"threshold":"4294967298"`, 1),
		strings.Replace(valid, `"threshold":"2"`, `"threshold":"18446744073709551615"`, 1),
		strings.Replace(valid, `"threshold":"2"`, `"threshold":"02"`, 1),
		strings.Replace(valid, `"threshold":"2"`, `"threshold":"1","threshold":"2"`, 1),
		strings.Replace(valid, `"threshold":"2"`, `"threshold":"2","value":{}`, 1),
		strings.Replace(valid, "/tm.PubKeySecp256k1", "/tm.PubKeyEd25519", 1),
		valid + "{}",
	} {
		if _, err := Parse(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

// TestIdentityEnforcesProductSevenKeyCapSeparatelyFromChainHeadroom verifies
// that Memba's 7-key product cap in Parse remains fail-closed even as gno
// v1.9.0 (#6602) raises the upstream chain ceiling to 32 keys / 16 signatures.
func TestIdentityEnforcesProductSevenKeyCapSeparatelyFromChainHeadroom(t *testing.T) {
	keysHex := []string{
		"0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798",
		"02c6047f9441ed7d6d3045406e95c07cd85c778e4b8cef3ca7abac09b95c709ee5",
		"02f9308a019258c31049344f85f89d5229b531c845836f99b08601f113bce036f9",
		"02e493dbf1c10d80f3581e4904930b1404cc6c13900ee0758474fa94abe8c4cd13",
		"022f8bde4d1a07209355b4a7250a5c5128e88b84bddc619ab7cba8d569b240efe4",
		"03fff97bd5755eeea420453a14355235d382f6472f8568a18b2f057a1460297556",
		"025cbdf0646e5db4eaa398f365f2ea7a0e3d419b7e0330e39ce92bddedcac4f9bc",
		"022f01e5e15cca351daff3843fb70f3c2f0a1bdd05e5af888a67784ef3e10a2a01",
	}
	build := func(n, threshold int) string {
		parts := make([]string, n)
		for i := range n {
			b, _ := hex.DecodeString(keysHex[i])
			parts[i] = fmt.Sprintf(`{"@type":"/tm.PubKeySecp256k1","value":"%s"}`, base64.StdEncoding.EncodeToString(b))
		}
		return fmt.Sprintf(`{"@type":"/tm.PubKeyMultisig","threshold":"%d","pubkeys":[%s]}`, threshold, strings.Join(parts, ","))
	}
	if pk, err := Parse(build(7, 4)); err != nil || len(pk.PubKeys) != 7 {
		t.Fatalf("7-key identity must remain accepted: err=%v len=%d", err, len(pk.PubKeys))
	}
	if _, err := Parse(build(8, 4)); err == nil {
		t.Fatal("8-key identity must remain rejected by Memba's 7-key product cap")
	}
}
