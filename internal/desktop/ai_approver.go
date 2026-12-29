package desktop

// The handshake between the AI assistant's page and the assistant itself.
//
// A destructive call — removing a stock from the watchlist, deleting a
// pool — waits for the user's word. The assistant asks the facade, the
// facade asks the page, and the page shows a card with a button: only
// then does the call run. Without a page to ask, the call is refused, so
// the assistant never removes anything on its own.

// registerAIApprover gives the facade the page's approver.
//
// The page is what the user reads, so it is what asks. When the service
// is not the facade itself — a test's fake, for instance — there is
// nothing to register and the assistant refuses the destructive calls.
func registerAIApprover(svc AIService, approver *aiApprover) {
	facade, ok := svc.(*Facade)
	if !ok || facade == nil {
		return
	}
	facade.aiApproverHolder.set(approver)
}
