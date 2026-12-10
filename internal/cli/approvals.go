package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func readApprovals(explicit, paths []string) ([]string, error) {
	approved := append([]string(nil), explicit...)
	for _, path := range paths {
		names, err := approvalFile(path)
		if err != nil {
			return nil, fmt.Errorf("read --allow-public-file %q: %w", path, err)
		}
		approved = append(approved, names...)
	}
	return approved, nil
}

func approvalFile(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("expected a regular file of at most 1 MiB")
	}
	data, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	var names []string
	scanner := bufio.NewScanner(data)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		raw := scanner.Text()
		if lineNumber == 1 {
			raw = strings.TrimPrefix(raw, "\ufeff")
		}
		line := strings.TrimSpace(raw)
		if line != "" && !strings.HasPrefix(line, "#") {
			names = append(names, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("line %d: %w", lineNumber+1, err)
	}
	return names, nil
}
