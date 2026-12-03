package exec

type ExpectedRuntimeError struct {
	Message     string
	Note        string
	Format      string
	Contains    []string
	NotContains []string
}
