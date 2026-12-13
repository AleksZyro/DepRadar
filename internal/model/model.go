// Package model defines the data shared by the scanner and its reports.
package model

type Ecosystem string

const (
	NPM    Ecosystem = "npm"
	Python Ecosystem = "python"
	Go     Ecosystem = "go"
	NuGet  Ecosystem = "nuget"
)

type VersionKind string

const (
	Exact       VersionKind = "exact"
	Range       VersionKind = "range"
	Unspecified VersionKind = "unspecified"
	Unsupported VersionKind = "unsupported"
)

type Status string

const (
	UpToDate    Status = "up_to_date"
	Patch       Status = "patch_update"
	Minor       Status = "minor_update"
	Major       Status = "major_update"
	Update      Status = "update_available"
	Unknown     Status = "unknown"
	Unavailable Status = "registry_unavailable"
)

func (s Status) Outdated() bool {
	return s == Patch || s == Minor || s == Major || s == Update
}

type Dependency struct {
	Lockfile  string      `json:"lockfile,omitempty"`
	Project   string      `json:"project"`
	Ecosystem Ecosystem   `json:"ecosystem"`
	Manifest  string      `json:"manifest"`
	Name      string      `json:"name"`
	Declared  string      `json:"declared,omitempty"`
	Kind      VersionKind `json:"version_kind"`
	Resolved  string      `json:"resolved,omitempty"`
	Current   string      `json:"current,omitempty"`
	Source    string      `json:"current_source,omitempty"`
	Skip      string      `json:"-"`
}

type Result struct {
	Dependency
	Latest string `json:"latest,omitempty"`
	Status Status `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type Project struct {
	Path       string      `json:"path"`
	Ecosystems []Ecosystem `json:"ecosystems"`
}

type Diagnostic struct {
	Manifest  string    `json:"manifest"`
	Ecosystem Ecosystem `json:"ecosystem"`
	Message   string    `json:"message"`
}

type Inventory struct {
	Projects     []Project
	Dependencies []Dependency
	Warnings     []string
	Diagnostics  []Diagnostic
}
