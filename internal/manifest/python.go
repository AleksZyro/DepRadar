package manifest

import (
	"bufio"
	"bytes"
	"regexp"
	"strings"

	"github.com/AleksZyro/DepRadar/internal/model"
	pep440 "github.com/aquasecurity/go-pep440-version"
)

var (
	pythonRequirement = regexp.MustCompile(`^([A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?)(?:\s*\[[A-Za-z0-9._, -]+\])?(?:\s*(.*))?$`)
	pythonComment     = regexp.MustCompile(`(?:^|\s+)#.*$`)
	pythonHash        = regexp.MustCompile(`\s+--hash(?:=|\s).*$`)
)

func requirementLines(data []byte, visit func(line string, number int)) error {
	var line strings.Builder
	s := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	s.Buffer(make([]byte, 4096), 1<<20)
	number, start := 0, 1
	for s.Scan() {
		number++
		part := strings.TrimSpace(pythonComment.ReplaceAllString(s.Text(), ""))
		if strings.HasSuffix(part, "\\") {
			line.WriteString(strings.TrimSuffix(part, "\\"))
			line.WriteByte(' ')
			if line.Len() > 1<<20 {
				return errInvalidRequirements
			}
			continue
		}
		line.WriteString(part)
		visit(strings.TrimSpace(pythonHash.ReplaceAllString(line.String(), "")), start)
		line.Reset()
		start = number + 1
	}
	if s.Err() != nil || line.Len() != 0 {
		return errInvalidRequirements
	}
	return nil
}

func pythonDependency(raw string) (model.Dependency, bool) {
	raw = strings.TrimSpace(raw)
	// Direct URL names can be inventoried, but never use their source URL.
	head, _, _ := strings.Cut(raw, ";")
	match := pythonRequirement.FindStringSubmatch(strings.TrimSpace(head))
	if match == nil {
		return model.Dependency{}, false
	}
	spec := strings.TrimSpace(match[2])
	if strings.HasPrefix(spec, "(") && strings.HasSuffix(spec, ")") {
		spec = strings.TrimSpace(spec[1 : len(spec)-1])
	}
	d := model.Dependency{Name: match[1], Declared: spec, Kind: model.Range}
	switch {
	case spec == "":
		d.Kind = model.Unspecified
	case strings.HasPrefix(spec, "@"):
		d.Declared, d.Kind, d.Skip = "", model.Unsupported, "direct Python reference"
	default:
		if spec[0] != '=' && spec[0] != '<' && spec[0] != '>' && spec[0] != '!' && spec[0] != '~' {
			return model.Dependency{}, false
		}
		if strings.HasPrefix(spec, "==") {
			pin := strings.TrimSpace(strings.TrimPrefix(spec, "=="))
			if _, err := pep440.Parse(pin); err == nil {
				d.Kind, d.Current, d.Source = model.Exact, pin, "declared_exact"
				return d, true
			}
		}
		if _, err := pep440.NewSpecifiers(spec); err != nil || strings.HasPrefix(spec, "===") {
			d.Kind, d.Skip = model.Unsupported, "unsupported Python version specifier"
		}
	}
	return d, true
}
