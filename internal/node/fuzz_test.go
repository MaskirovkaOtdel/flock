package node

import "testing"

// FuzzSatisfies fuzzes the hand-rolled semver range matching in semver.go.
func FuzzSatisfies(f *testing.F) {
	f.Add("22.11.0", "^20.17.0 || >=22.9.0")
	f.Add("20.0.0", "18 - 20")
	f.Add("22.11.0", ">= 18")
	f.Add("1.2.3", "20.x")
	f.Add("99999999999999999999.0.0", "*")
	f.Add("22.11.0", "....")
	f.Add("22.11.0", "")
	f.Fuzz(func(t *testing.T, version, rng string) {
		_ = Satisfies(version, rng)
	})
}
