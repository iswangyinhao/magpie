package redact

import (
	"encoding/json"
	"strings"
	"testing"
)

// #11298: the dollar sign belongs to the password, not outside its mask.
func TestDollarPasswordWholeValue(t *testing.T) {
	for _, secret := range []string{"$k9#mPq2v1", strings.Join([]string{"a9", "$", "k#mPq2v1"}, ""), "$k9mPq2v1$"} {
		for _, in := range []string{"Password: " + secret, "DB_PASS=" + secret, `{"password":"` + secret + `"}`, "密码：" + secret} {
			t.Run(in, func(t *testing.T) {
				out, n := Mask(in, Options{Secrets: true})
				if n != 1 || strings.Contains(unmarked(out), "$") || !HasPlaceholder(out) {
					t.Fatalf("whole password must be masked: %q => %q (%d)", in, out, n)
				}
				if got := Restore(out, true); got != in {
					t.Fatalf("restore: got %q, want %q", got, in)
				}
			})
		}
	}
}

func TestDollarPasswordReferencesStay(t *testing.T) {
	for _, ref := range []string{"$DB_PASS", "${DB_PASS}", "$PASSWORD123", "${PASSWORD123}", "$(read_password)", "$env:DB_PASS", "$script:PASSWORD123", "$1", "$$"} {
		for _, in := range []string{"password=" + ref, `{"password":"` + ref + `"}`, "密码：" + ref} {
			if out, n := Mask(in, Options{Secrets: true}); n != 0 || out != in {
				t.Errorf("reference must stay: %q => %q (%d)", in, out, n)
			}
		}
	}
}

func TestDollarPasswordJSON(t *testing.T) {
	const command = `{"password":"$k9#mPq2v1"}`
	for _, in := range [][]byte{
		[]byte(`{"messages":[{"role":"user","content":"Password: $k9#mPq2v1"}]}`),
		chatWithCall(command),
	} {
		out, n := MaskJSON(in, Options{Secrets: true})
		if n != 1 || !json.Valid(out) || strings.Contains(unmarked(string(out)), "$") {
			t.Fatalf("JSON must mask the whole password and stay valid: %s (%d)", out, n)
		}
		if got := Restore(string(out), true); got != string(in) {
			t.Fatalf("JSON restore: got %s, want %s", got, in)
		}
	}
}

func TestDollarPasswordModelMissesPrefix(t *testing.T) {
	const in = "Password: $k9#mPq2v1"
	f := &fakeModel{values: map[string]string{"k9#mPq2v1": "secret"}}
	out, n := Mask(in, Options{Secrets: true, Model: f.find})
	if n != 1 || strings.Contains(unmarked(out), "$") || Restore(out, true) != in {
		t.Fatalf("model's partial span must not leave the dollar sign: %q (%d)", out, n)
	}
}
