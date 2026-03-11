package golden

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/weaweawe01/twig-ast/internal/parser"
)

type Case struct {
	Category     string
	Name         string
	TemplatePath string
	ExpectedPath string
}

type Result struct {
	Case   Case
	Equal  bool
	GoAST  string
	PHPAST string
	Diff   string
}

func DiscoverCases(casesDir string, expectedDir string) ([]Case, error) {
	expectedPaths, err := filepath.Glob(filepath.Join(expectedDir, "*", "*.txt"))
	if err != nil {
		return nil, err
	}
	sort.Strings(expectedPaths)

	cases := make([]Case, 0, len(expectedPaths))
	for _, expectedPath := range expectedPaths {
		category := filepath.Base(filepath.Dir(expectedPath))
		base := strings.TrimSuffix(filepath.Base(expectedPath), ".txt")
		templatePath := filepath.Join(casesDir, category, base+".txt")
		if _, err := os.Stat(templatePath); err != nil {
			return nil, fmt.Errorf("missing template for %s/%s: %w", category, base, err)
		}

		cases = append(cases, Case{
			Category:     category,
			Name:         base,
			TemplatePath: templatePath,
			ExpectedPath: expectedPath,
		})
	}

	return cases, nil
}

func CompareCase(c Case) (Result, error) {
	templateBytes, err := os.ReadFile(c.TemplatePath)
	if err != nil {
		return Result{}, err
	}
	phpASTBytes, err := os.ReadFile(c.ExpectedPath)
	if err != nil {
		return Result{}, err
	}

	goAST := ""
	if c.Category == "error" {
		_, err = parser.ParseNamedTemplate(c.Name, string(templateBytes))
		if err == nil {
			return Result{}, fmt.Errorf("expected syntax error for case %s", c.Name)
		}
		goAST = err.Error()
	} else {
		module, err := parser.ParseNamedTemplate(c.Name, string(templateBytes))
		if err != nil {
			return Result{}, err
		}
		goAST = module.String()
	}
	phpAST := strings.TrimSpace(string(phpASTBytes))
	equal, diff := compareAST(goAST, phpAST)

	return Result{
		Case:   c,
		Equal:  equal,
		GoAST:  goAST,
		PHPAST: phpAST,
		Diff:   diff,
	}, nil
}

func compareAST(goAST string, phpAST string) (bool, string) {
	goLines := normalizedLines(goAST)
	phpLines := normalizedLines(phpAST)

	limit := len(goLines)
	if len(phpLines) > limit {
		limit = len(phpLines)
	}

	for i := 0; i < limit; i++ {
		var left string
		var right string
		if i < len(goLines) {
			left = goLines[i]
		}
		if i < len(phpLines) {
			right = phpLines[i]
		}
		if left != right {
			return false, fmt.Sprintf("line %d:\n  go:  %s\n  php: %s", i+1, left, right)
		}
	}

	return true, ""
}

func normalizedLines(input string) []string {
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(input), "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimLeft(line, " \t"))
	}
	return out
}

func RefreshPHPOutputs(projectRoot string, outputDir string, name string) error {
	args := []string{"1.php", "--output-dir=" + outputDir}
	if name != "" {
		args = append(args, "--name="+name)
	}

	cmd := exec.Command("php", args...)
	cmd.Dir = projectRoot

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("php baseline generation failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
