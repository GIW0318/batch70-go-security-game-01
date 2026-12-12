package task

// policyEntry couples one public policy view with the committed rules and the
// decision keys that share its quotas.
type policyEntry struct {
	view         Policy
	rules        []string
	decisionKeys map[string]struct{}
}

// newPolicyEntry builds one empty policy entry at its first generation.
func newPolicyEntry(id string) *policyEntry {
	return &policyEntry{
		view: Policy{
			ID:         id,
			State:      PolicyActive,
			Generation: 1,
		},
		decisionKeys: make(map[string]struct{}),
	}
}

// decisionBook is the policy table and decision cache side of the ledger.
type decisionBook struct {
	policies  map[string]*policyEntry
	decisions map[string]map[string]*Decision
}

// newDecisionBook builds an empty policy table and decision cache.
func newDecisionBook() decisionBook {
	return decisionBook{
		policies:  make(map[string]*policyEntry),
		decisions: make(map[string]map[string]*Decision),
	}
}

// cacheSize reports how many decision slots are held by one policy.
func (p *policyEntry) cacheSize() int {
	if p == nil {
		return 0
	}
	return len(p.decisionKeys)
}
