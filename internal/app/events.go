package app

import "github.com/egoist/mygo"

// registerEvents wires the application lifecycle callbacks and the one system
// event the engine cannot see from its sockets: a resume from sleep. Run
// calls it once, before Run.
func (a *App) registerEvents() {
	// The engine cannot see a system sleep from its sockets: the connection
	// usually dies without a close event, so a resumed machine would stream
	// into the void forever. Hand it the wake explicitly.
	mygo.Power.OnResume(a.eng.Resumed)

	mygo.App.OnSecondInstance(func(_ []string, _ string) { a.showWindow() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
		if a.latencyTimer != nil {
			a.latencyTimer.Stop()
		}
		if a.latencyHoldTimer != nil {
			a.latencyHoldTimer.Stop()
		}
		a.power.stop()
		a.eng.Stop()
	})
	// Windows leaves a tray icon behind after its app until the pointer
	// passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnLocaleChanged(func(string) { a.onLocaleChanged() })
	mygo.App.OnQuit(func() { close(a.quit) })
	mygo.App.WhenReady(a.ready)
}
