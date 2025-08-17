package responses

import jsonlog "github.com/witpeek/helpers/logger"

var logger *jsonlog.Logger

// InjectLogger allows you to inject your app's logger into the responses package
func InjectLogger(l *jsonlog.Logger) {
	logger = l
}
