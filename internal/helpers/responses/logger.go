package responses

import "github.com/witpeek/internal/jsonlog"

var logger *jsonlog.Logger

// InjectLogger allows you to inject your app's logger into the responses package
func InjectLogger(l *jsonlog.Logger) {
	logger = l
}
