package project

import "testing"

// FuzzParseLine fuzzes .flockrc line parsing.
func FuzzParseLine(f *testing.F) {
	f.Add("php=8.4\n")
	f.Add("node = 22\n")
	f.Add("# comment\n")
	f.Add("=value\n")
	f.Add("key=\n")
	f.Add("")
	f.Fuzz(func(t *testing.T, line string) {
		_, _, _ = parseLine(line)
	})
}

// FuzzValidVersion fuzzes tool version validation.
func FuzzValidVersion(f *testing.F) {
	f.Add("php", "8.4")
	f.Add("node", "22.1.0")
	f.Add("php", "../../etc")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, tool, version string) {
		_ = ValidVersion(tool, version)
	})
}
