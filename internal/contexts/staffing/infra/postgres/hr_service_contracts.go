package postgres

import (
	"context"
	"errors"

	h "chnhcm.local/chnhcm/internal/contexts/staffing/application/hireprep"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// ContractRelationships starts with a recognized person. Each relationship
// gets its own decision even if none of the person's terms is visible.
func (s *Store) ContractRelationships(ctx context.Context, c f.Credentials, person string) (out []h.ContractRelationship, err error) {
	out = []h.ContractRelationship{}
	if !f.ValidID(person) {
		return nil, unavailableServiceOwner()
	}
	err = s.within(ctx, c, false, true, func(u *unit) error {
		recognized, _, e := s.HirePeople.RecognizedPeople(u.transactionContext(ctx), c, []string{person}, "")
		if e != nil {
			return e
		}
		if len(recognized) != 1 {
			return unavailableServiceOwner()
		}
		rows, e := u.tx.Query(ctx, `SELECT id::text FROM staffing.employment WHERE instance_id=$1 AND person_id=$2 ORDER BY lower(period),id`, s.Instance, person)
		if e != nil {
			return e
		}
		ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
		if e != nil {
			return e
		}
		for _, id := range ids {
			p, e := u.serviceSchedules(ctx, id, "", false)
			if e != nil {
				return e
			}
			if p.owner.Cancelled {
				continue
			}
			line := h.ContractRelationship{Employment: id, Period: p.owner.Lifetime}
			line.Service, e = u.serviceAllowed(ctx, p, "read")
			if e != nil {
				return e
			}
			_, e = u.contractScope(ctx, id, p.today, true, false)
			if e != nil {
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Status != 403 && fault.Status != 404 {
					return e
				}
			}
			line.Contracts = e == nil
			line.Terms, e = u.serviceTermLinks(ctx, id)
			if e != nil {
				return e
			}
			if line.Contracts || line.Service || len(line.Terms) > 0 {
				out = append(out, line)
			}
		}
		return nil
	})
	return
}

// A recognized person can have a readable term exception while the employment
// itself belongs to another center. Only return individually authorized terms.
func (u *unit) serviceTermLinks(ctx context.Context, employment string) ([]h.HRServiceTermLink, error) {
	rows, err := u.tx.Query(ctx, "SELECT id,record_number FROM staffing.assignment WHERE instance_id=$1 AND employment_id=$2 ORDER BY record_number,lower(period),id", u.store.Instance, employment)
	if err != nil {
		return nil, err
	}
	terms, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (term h.HRServiceTermLink, e error) {
		e = row.Scan(&term.Assignment, &term.RecordNumber)
		return
	})
	if err != nil {
		return nil, err
	}
	var visible []h.HRServiceTermLink
	for _, term := range terms {
		p, e := u.serviceSchedules(ctx, employment, term.Assignment, false)
		if e != nil {
			return nil, e
		}
		if p.owner.Cancelled {
			continue
		}
		ok, e := u.serviceAllowed(ctx, p, "read")
		if e != nil {
			return nil, e
		}
		if ok {
			term.Period = p.owner.Lifetime
			visible = append(visible, term)
		}
	}
	return visible, nil
}

func (s *Store) OriginalContract(ctx context.Context, c f.Credentials, id string) (out h.Contract, err error) {
	if !f.ValidID(id) {
		return out, unavailableServiceOwner()
	}
	err = s.within(ctx, c, false, true, func(u *unit) error {
		var employment string
		e := u.tx.QueryRow(ctx, `SELECT employment_id FROM staffing.employment_contract WHERE instance_id=$1 AND id=$2`, s.Instance, id).Scan(&employment)
		if errors.Is(e, pgx.ErrNoRows) {
			return unavailableServiceOwner()
		}
		if e != nil {
			return e
		}
		a, e := u.contractScope(ctx, employment, "", true, false)
		if e != nil {
			return e
		}
		history, e := u.contractAllowed(ctx, a, "contract.history", "")
		if e != nil {
			return e
		}
		if !history {
			return serviceDenied()
		}
		p, e := u.serviceSchedules(ctx, employment, "", false)
		if e != nil {
			return e
		}
		rows, e := u.contractRows(ctx, employment)
		if e != nil {
			return e
		}
		for _, row := range rows {
			if row.ID == id {
				if p.legacyContractAccess() {
					hideContractServiceAdoptions(&row)
				}
				out = row
				return nil
			}
		}
		return unavailableServiceOwner()
	})
	return
}
