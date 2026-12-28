package analysis

type Pass struct {
	ReadFile func(string) ([]byte, error)
}

type Analyzer struct {
	Run func(*Pass) (any, error)
}

type Unrelated struct {
	Run func(*Pass) (any, error)
}
