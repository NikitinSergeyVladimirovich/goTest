package httpserver

type ctxKey int

const (
	keyUserID ctxKey = iota
	keyRole
)
