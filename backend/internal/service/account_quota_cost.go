package service

func (p *postUsageBillingParams) accountQuotaCost() float64 {
	if p.AccountQuotaCostOverride != nil {
		return *p.AccountQuotaCostOverride
	}
	return p.Cost.TotalCost * p.AccountRateMultiplier
}
