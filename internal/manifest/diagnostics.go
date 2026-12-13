package manifest

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/mod/modfile"
)

var (
	errUnreadableManifest  = errors.New("cannot read a regular manifest file")
	errOversizeManifest    = errors.New("manifest exceeds the size limit")
	errUnsupportedLock     = errors.New("unsupported lockfile version or layout")
	errInvalidRequirements = errors.New("invalid requirements line or unfinished continuation")
)

// Parser errors can include snippets and local values. Report only safe metadata.
func parseMessage(err error) string {
	for _, safe := range []error{errUnreadableManifest, errOversizeManifest, errUnsupportedLock, errInvalidRequirements} {
		if errors.Is(err, safe) {
			return safe.Error()
		}
	}
	var jsonSyntax *json.SyntaxError
	var jsonType *json.UnmarshalTypeError
	var xmlSyntax *xml.SyntaxError
	var tomlError *toml.DecodeError
	var modErrors modfile.ErrorList
	switch {
	case errors.As(err, &jsonSyntax):
		return fmt.Sprintf("invalid JSON at byte %d", jsonSyntax.Offset)
	case errors.As(err, &jsonType):
		return fmt.Sprintf("unexpected JSON value type at byte %d", jsonType.Offset)
	case errors.As(err, &xmlSyntax):
		return fmt.Sprintf("invalid XML at line %d", xmlSyntax.Line)
	case errors.As(err, &tomlError):
		line, column := tomlError.Position()
		return fmt.Sprintf("invalid TOML at line %d, column %d", line, column)
	case errors.As(err, &modErrors) && len(modErrors) != 0:
		return fmt.Sprintf("invalid Go module declaration at line %d", modErrors[0].Pos.Line)
	default:
		return "invalid manifest structure"
	}
}
