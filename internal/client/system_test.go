package client

import "testing"

func TestValidateSystemName(t *testing.T) {
	for _, n := range []string{"a", "NETGEARA66242", "ap-1", "1f", "abcdefghijklmno"} {
		if err := ValidateSystemName(n); err != nil {
			t.Errorf("%q: %v", n, err)
		}
	}
	for _, n := range []string{"", "abcdefghijklmnop", "-ap", "ap-", "123", "ap_1", "ap 1", "ap.example", "居間", "ap\n"} {
		if err := ValidateSystemName(n); err == nil {
			t.Errorf("%q should be invalid", n)
		}
	}
}
