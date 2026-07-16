package domain

import "time"

// LineItem is a priced, aggregated charge for one (resource, service) over the
// billing period. Amount is already rounded to currency minor units.
type LineItem struct {
	ResourceID  string
	ServiceType string
	Quantity    Money // aggregated quantity for the resource
	Unit        string
	Amount      Money // rounded charge
}

// Invoice is the assembled result for one user over a half-open period
// [PeriodStart, PeriodEnd). LineItems are in deterministic (sorted) order and
// Total is the sum of the already-rounded line-item amounts.
type Invoice struct {
	UserID          string
	PeriodStart     time.Time
	PeriodEnd       time.Time // exclusive
	LineItems       []LineItem
	ServiceSubtotal map[string]Money
	Total           Money
}
