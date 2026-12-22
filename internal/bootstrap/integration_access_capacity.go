//go:build integration && accesscapacity

package bootstrap

// StopDraftCleanupForCapacity prevents a background draft sweep from
// reconnecting while the disposable test database is copied or replaced.
// No production build or other runtime shares this fixture.
func (r *Runtime) StopDraftCleanupForCapacity() {
	if r.draftCleanupCancel != nil {
		r.draftCleanupCancel()
		<-r.draftCleanupDone
	}
}
