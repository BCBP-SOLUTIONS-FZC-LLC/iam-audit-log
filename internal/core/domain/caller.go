package domain

// CallerBinding is what one mesh principal may claim on the internal write
// routes (LLD §10.2): the system roles it may present and the source_service
// values it may write.
type CallerBinding struct {
	Roles   []string `json:"roles" yaml:"roles"`
	Sources []string `json:"sources" yaml:"sources"`
}
