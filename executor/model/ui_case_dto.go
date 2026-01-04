package model

// UICaseListResponse wraps list results.
type UICaseListResponse struct {
	Cases []*UICase `json:"cases"`
	Total int       `json:"total"`
}

// UICaseResponse wraps a single case.
type UICaseResponse struct {
	Case *UICase `json:"case"`
}
