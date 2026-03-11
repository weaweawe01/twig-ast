package golden

import (
	"path/filepath"
	"testing"
)

func TestComparePHPGoldenOutputs(t *testing.T) {
	moduleRoot, err := filepath.Abs("../..")
	if err != nil {
		t.Fatalf("Abs failed: %v", err)
	}
	projectRoot, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatalf("Abs failed: %v", err)
	}
	phpOutputDir := filepath.Join(moduleRoot, "php_output")
	casesDir := filepath.Join(moduleRoot, "tests", "golden", "cases")
	expectedDir := filepath.Join(moduleRoot, "tests", "golden", "expected")

	if err := RefreshPHPOutputs(projectRoot, phpOutputDir, ""); err != nil {
		t.Fatalf("RefreshPHPOutputs returned error: %v", err)
	}

	cases, err := DiscoverCases(casesDir, expectedDir)
	if err != nil {
		t.Fatalf("DiscoverCases returned error: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("expected at least one discovered case")
	}

	for _, c := range cases {
		result, err := CompareCase(c)
		if err != nil {
			t.Fatalf("CompareCase(%s) returned error: %v", c.Name, err)
		}
		if !result.Equal {
			t.Fatalf("case %s mismatch:\n%s", c.Name, result.Diff)
		}
	}
}
