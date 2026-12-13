package manifest

import (
	"bufio"
	"bytes"
	"strconv"
	"strings"
)

type yarnLock map[string]lockedNPMVersion

func parseYarnLock(data []byte) (yarnLock, error) {
	lock := make(yarnLock)
	var keys []string
	var version, resolved string
	var header, invalid bool
	commit := func() {
		for _, key := range keys {
			_, duplicate := lock[key]
			lock[key] = lockedNPMVersion{version: version, private: !publicYarnTarball(resolved), ambiguous: duplicate || invalid}
		}
	}
	s := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	s.Buffer(make([]byte, 4096), 1<<20)
	for s.Scan() {
		line := s.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "# yarn lockfile v1" && len(keys) == 0 {
			header = true
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !header {
			return nil, errUnsupportedLock
		}
		if line[0] != ' ' {
			commit()
			descriptors, ok := strings.CutSuffix(line, ":")
			if !ok {
				return nil, errInvalidManifest
			}
			keys, ok = yarnDescriptors(descriptors)
			if !ok {
				return nil, errInvalidManifest
			}
			version, resolved, invalid = "", "", false
			continue
		}
		if len(keys) == 0 || !strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "   ") {
			continue
		}
		field, raw, ok := strings.Cut(line[2:], " ")
		if !ok {
			continue
		}
		switch field {
		case "version":
			value, ok := yarnScalar(raw)
			invalid = invalid || !ok || version != ""
			version = value
		case "resolved":
			value, ok := yarnScalar(raw)
			invalid = invalid || !ok || resolved != ""
			resolved = value
		}
	}
	if s.Err() != nil {
		return nil, errInvalidManifest
	}
	if !header {
		return nil, errUnsupportedLock
	}
	commit()
	return lock, nil
}

func yarnScalar(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, `"`) {
		value, err := strconv.Unquote(raw)
		return value, err == nil && value != ""
	}
	return raw, raw != "" && !strings.ContainsAny(raw, " \t\"")
}

func yarnDescriptors(raw string) ([]string, bool) {
	var keys []string
	for raw != "" {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return nil, false
		}
		var value string
		if raw[0] == '"' {
			quoted, err := strconv.QuotedPrefix(raw)
			if err != nil {
				return nil, false
			}
			value, _ = strconv.Unquote(quoted)
			raw = strings.TrimSpace(raw[len(quoted):])
		} else {
			end := strings.IndexByte(raw, ',')
			if end < 0 {
				end = len(raw)
			}
			value = strings.TrimSpace(raw[:end])
			raw = raw[end:]
		}
		if value == "" || !strings.Contains(strings.TrimPrefix(value, "@"), "@") {
			return nil, false
		}
		keys = append(keys, value)
		if raw != "" {
			if raw[0] != ',' || len(raw) == 1 {
				return nil, false
			}
			raw = raw[1:]
		}
	}
	return keys, len(keys) != 0
}
