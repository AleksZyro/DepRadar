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
	first := true
	for scanner.Scan() {
		raw := scanner.Text()
		if first {
			raw = strings.TrimPrefix(raw, "\ufeff")
			first = false
		}
		line := strings.TrimSpace(raw)
		if line != "" && !strings.HasPrefix(line, "#") {
			names = append(names, line)
		}
	}
	return names, scanner.Err()
}
