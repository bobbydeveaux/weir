package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// The queries in sql/ that are put together from parts, or are a part of
// others, are pinned here by their sha256. A change to a part changes every
// query built from it, and nothing else would say so: change the part, read
// each query that uses it, and then change the hash.
func TestQueriesBuiltFromPartsAreTheOnesThatWereRead(t *testing.T) {
	pinned := map[string]struct{ query, sum string }{
		"the usage summary, with its parts in place": {usageSQL, "4dd5724379d5400afeedc0078c38bf529e300acf46c9bc560fe3ff971e14cb36"},
		"the runs the usage summary counts":          {usageRunsSQL, "662dc32ae8dfc6ff1687abbbd2650a8a8e5eabe5bec35c564f091879cdee8361"},
		"the model calls the usage summary counts":   {usageCallsSQL, "ee46830ef474426887bd17abdf7b267b7e8e480aa56f3fa553ba657a623888b1"},
		"the files of each step's most recent visit": {latestFiles, "f7515745cbe510b272a695ccd88887f88f86fa22d1dd374089c0ca18244422b0"},
	}
	for name, q := range pinned {
		sum := sha256.Sum256([]byte(q.query))
		if got := hex.EncodeToString(sum[:]); got != q.sum {
			t.Errorf("%s now hashes to %s, and %s is pinned", name, got, q.sum)
		}
	}
	// Every part named in usage.sql was put in, and each is scoped to the workspace.
	if strings.Contains(usageSQL, "{{") {
		t.Errorf("the usage summary still names a part: %s", usageSQL)
	}
	if n := strings.Count(usageSQL, "r.workspace_id = $1::uuid"); n != 5 {
		t.Errorf("the usage summary is scoped to the workspace in %d places, want 5: its three counts of runs and two of model calls", n)
	}
}
