package deps

import "fmt"

func (app *Dependencies) BackgroundRoutine(fn func()) {
	app.Wg.Add(1)
	go func() {
		defer app.Wg.Done()
		defer func() {
			if err := recover(); err != nil {
				app.Logger.PrintError(fmt.Errorf("%s", err), nil)
			}

		}()
		fn()
	}()
}
