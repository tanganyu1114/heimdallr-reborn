package probe

import "testing"

// TestIdentitySeparatesDistinctAnswers verifies two distinct answers never
// share one entry of the cache.
//
// The identity used to be a delimited string, so a configuration named
// "nginx.conf|1/2" and the second context of "nginx.conf" produced the same
// key: one caller would then be answered with the probe of another.
func TestIdentitySeparatesDistinctAnswers(t *testing.T) {
	cases := []struct {
		name string
		left Identity
		// right differs from left in one field only.
		right Identity
	}{
		{
			name:  "a delimiter inside the configuration",
			left:  NewIdentity("caller", "web.example.com", "nginx.conf|1/2", nil),
			right: NewIdentity("caller", "web.example.com", "nginx.conf", []int{1, 2}),
		},
		{
			name:  "a delimiter inside the server name",
			left:  NewIdentity("caller", "web.example.com|nginx.conf", "sites.conf", nil),
			right: NewIdentity("caller", "web.example.com", "nginx.conf|sites.conf", nil),
		},
		{
			name:  "a delimiter inside the caller",
			left:  NewIdentity("caller|web.example.com", "nginx.conf", "sites.conf", nil),
			right: NewIdentity("caller", "web.example.com|nginx.conf", "sites.conf", nil),
		},
		{
			name:  "the depth of the position",
			left:  NewIdentity("caller", "web.example.com", "nginx.conf", []int{1, 2}),
			right: NewIdentity("caller", "web.example.com", "nginx.conf", []int{12}),
		},
		{
			name:  "the isolation of the caller",
			left:  NewIdentity("caller", "web.example.com", "nginx.conf", nil),
			right: NewIdentity("", "web.example.com", "nginx.conf", nil),
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.left == testCase.right {
				t.Fatal("two distinct answers share one identity")
			}
			if testCase.left.Canonical() == testCase.right.Canonical() {
				t.Fatal("two distinct answers share one single flight key")
			}
		})
	}
}

// TestIdentityIsStable verifies the identity of one answer does not depend on
// how it was built.
func TestIdentityIsStable(t *testing.T) {
	first := NewIdentity("caller", "web.example.com", "nginx.conf", []int{1, 2})
	second := NewIdentity("caller", "web.example.com", "nginx.conf", []int{1, 2})
	if first != second {
		t.Fatal("the same answer got two identities")
	}
	if first.Canonical() != second.Canonical() {
		t.Fatal("the same answer got two single flight keys")
	}
	if rendered := first.String(); rendered != "caller|web.example.com|nginx.conf|1/2" {
		t.Fatalf("unexpected rendering: %q", rendered)
	}
}

// TestTargetIgnoresTheCaller verifies the gate counts its interval per probed
// service, not per caller: two credentials must not turn one target into two
// probes.
func TestTargetIgnoresTheCaller(t *testing.T) {
	target := Target("web.example.com", "nginx.conf", []int{3})
	if target.Caller != "" {
		t.Fatalf("the probe target carries the caller %q", target.Caller)
	}
	if target != NewIdentity("", "web.example.com", "nginx.conf", []int{3}) {
		t.Fatal("the probe target depends on more than the probed service")
	}
}
