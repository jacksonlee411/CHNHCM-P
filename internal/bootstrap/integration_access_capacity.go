//go:build integration

package bootstrap

// StopDraftCleanupForCapacity prevents a background draft sweep from
// reconnecting during a database copy or adding calls to a measured request.
// No production build or other runtime shares this fixture.
func (r *Runtime) StopDraftCleanupForCapacity() {
	if r.draftCleanupCancel != nil {
		r.draftCleanupCancel()
		<-r.draftCleanupDone
	}
}
