package postgres

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"reflect"
	"slices"
	"time"

	comp "chnhcm.local/chnhcm/internal/contexts/compensation/public"
	d "chnhcm.local/chnhcm/internal/contexts/payroll/domain"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	w "chnhcm.local/chnhcm/internal/contexts/worktime/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

type trialProgramWindow struct {
	program  p.CalculationProgram
	parts    []memberWindow
	instance string
	labels   map[string]calculationLabels
}

type calculationLabels struct{ code, name, unit string }

func (w trialProgramWindow) elementLabel(part memberWindow, item p.CalculationElement) p.CalculationElement {
	if labels, ok := w.labels[part.calculationRevision]; ok {
		item.Code, item.Name, item.Unit = labels.code, labels.name, labels.unit
	}
	return item
}

func (s *Store) trialProgramWindows(ctx context.Context, u *unit, members []memberWindow) ([]trialProgramWindow, error) {
	var out []trialProgramWindow
	byRevisionAndCalendar := map[[2]string]int{}
	for _, member := range members {
		rows, err := u.tx.Query(ctx, `SELECT `+calculationProgramIdentity+`, lower(r.period * daterange($3::date,$4::date,'[)'))::text,
upper(r.period * daterange($3::date,$4::date,'[)'))::text
FROM payroll.calculation_program p JOIN payroll.calculation_program_period r ON (p.instance_id,p.id)=(r.instance_id,r.program_id)
WHERE p.instance_id=$1 AND p.definition_id=$2 AND r.period && daterange($3::date,$4::date,'[)') ORDER BY lower(r.period)`,
			s.Instance, member.basis.Group.Definition, member.span.From, member.span.Until)
		if err != nil {
			return nil, err
		}
		type selected struct {
			program p.CalculationProgram
			span    f.Period
		}
		selectedPrograms, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v selected, err error) {
			p := &v.program
			var at time.Time
			err = row.Scan(&p.ID, &p.Definition, &p.Revision, &p.Predecessor, &p.From, &p.Deleted, &at, &v.span.From, &v.span.Until)
			p.RecordedAt = at.UTC().Format(time.RFC3339Nano)
			return
		})
		if err != nil {
			return nil, err
		}
		for _, use := range selectedPrograms {
			key := [2]string{use.program.Revision, member.basis.Calendar.ID}
			index, ok := byRevisionAndCalendar[key]
			if !ok {
				if err = s.loadCalculationProgram(ctx, u, &use.program); err != nil {
					return nil, err
				}
				index = len(out)
				byRevisionAndCalendar[key] = index
				out = append(out, trialProgramWindow{program: use.program})
			}
			part := member
			part.span = use.span
			part.calculationRevision = use.program.Revision
			out[index].parts = append(out[index].parts, part)
		}
	}
	return out, nil
}

type configuredEarning struct {
	line               p.Line
	amount             *big.Rat
	fullAmount         *big.Rat
	assigned           []datedBasisAmount
	distributed        []datedBasisAmount
	undatedQuantity    bool
	coveredRounding    *d.Rounding
	precedingUnrounded *big.Rat
	proration          string
	position           int
}

type datedBasisAmount struct {
	businessAt string
	amount     *big.Rat
}

type configuredBasis struct {
	d.CalculationBasis
	// Dated share already included in the original full-precision total.
	fullInputs      big.Rat
	assigned        []datedBasisAmount
	distributed     []datedBasisAmount
	undatedQuantity bool
}

type configuredTrial struct {
	ctx              context.Context
	store            *Store
	unit             *unit
	trial            *p.Trial
	assignment       string
	period           f.Period
	absence          WorktimeObservation
	attendance       *w.Publication
	inputs           []onceInputRecord
	adopted          []p.Line
	stopped          bool
	checkingBasis    bool
	publishedSources map[string][]comp.PeriodDelivery
}

func (s *Store) appendConfiguredEarnings(ctx context.Context, u *unit, trial *p.Trial, period f.Period, members []memberWindow, absence WorktimeObservation) (bool, error) {
	windows, err := s.trialProgramWindows(ctx, u, members)
	if err != nil {
		return false, err
	}
	work := configuredTrial{ctx: ctx, store: s, unit: u, trial: trial, assignment: trial.Assignment, period: period, absence: absence}
	if len(windows) > 0 {
		work.inputs, err = s.currentOnceInputs(ctx, u, trial.Assignment, trial.PeriodID)
		if err != nil {
			return false, err
		}
		if trial.CalculationDigest, err = work.calculationDigest(windows); err != nil {
			return false, err
		}
	}
	if err := work.calculatePrograms(windows); err != nil {
		return false, err
	}
	return work.stopped || slices.ContainsFunc(trial.Lines, func(line p.Line) bool { return line.Calculation != nil }), nil
}

func (c *configuredTrial) calculationDigest(windows []trialProgramWindow) (string, error) {
	if len(windows) == 0 {
		return "", nil
	}
	type ruleUse struct {
		Program, Calendar, Membership string
		From, Until                   string
	}
	type inputUse struct {
		Revision, Program, PayerRule string
		Window                       f.Period
	}
	facts := struct {
		Rules  []ruleUse
		Inputs []inputUse
	}{}
	for _, window := range windows {
		for _, member := range window.parts {
			facts.Rules = append(facts.Rules, ruleUse{window.program.Revision, member.basis.Calendar.Revision, member.basis.Membership, member.span.From, member.span.Until})
		}
		// Preserve the ordering of the original entries, but only bind entries
		// that survive the same STOP precedence used to compute the wage.
		used := map[string][]inputUse{}
		for _, item := range window.program.Elements {
			// A new owner of an adopted component can invalidate a trial
			// even if no manual entries were made. Keep its digest format.
			if len(c.inputs) == 0 && item.Method != string(d.AdoptedAmount) {
				continue
			}
			records, app, err := c.applicableInputs(window, item)
			if err != nil {
				return "", err
			}
			for _, stop := range app.Stops {
				used[stop.ID] = append(used[stop.ID], inputUse{stop.Revision, window.program.Revision, "", stop.Window})
			}
			for _, entry := range app.Applied {
				used[entry.ID] = []inputUse{{entry.Revision, window.program.Revision, records[entry.ID].payerRule, entry.Window}}
			}
		}
		for _, input := range c.inputs {
			facts.Inputs = append(facts.Inputs, used[input.ID]...)
		}
	}
	value, err := json.Marshal(facts)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:]), nil
}

func (s *Store) calculationChanged(ctx context.Context, u *unit, trial p.Trial) (bool, error) {
	if len(trial.Attributions) == 0 {
		return false, nil
	}
	var applicable bool
	err := u.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM payroll.calculation_program p
JOIN payroll.calculation_program_period r ON (p.instance_id,p.id)=(r.instance_id,r.program_id)
WHERE p.instance_id=$1 AND r.period && daterange($2::date,$3::date,'[)'))`, s.Instance,
		monthPeriod(trial.Month).From, monthPeriod(trial.Month).Until).Scan(&applicable)
	if err != nil || !applicable && trial.CalculationDigest == "" {
		return false, err
	}
	active, err := s.activeWindows(ctx, u, trial.Assignment, monthPeriod(trial.Month))
	if err != nil {
		return false, err
	}
	var members []memberWindow
	for _, span := range active {
		parts, err := s.memberWindows(ctx, u, trial.Assignment, trial.PeriodID, span)
		if inputTargetUnavailable(err) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		members = append(members, parts...)
	}
	windows, err := s.trialProgramWindows(ctx, u, members)
	if err != nil {
		return false, err
	}
	inputs, err := s.currentOnceInputs(ctx, u, trial.Assignment, trial.PeriodID)
	if err != nil {
		return false, err
	}
	work := configuredTrial{ctx: ctx, store: s, unit: u, assignment: trial.Assignment, period: monthPeriod(trial.Month), inputs: inputs}
	current, err := work.calculationDigest(windows)
	if inputTargetUnavailable(err) {
		return true, nil
	}
	return current != trial.CalculationDigest, err
}

func (c *configuredTrial) calculatePrograms(windows []trialProgramWindow) error {
	instances, err := calculationInstances(windows)
	if err != nil {
		return err
	}
	c.adopted = c.trial.Lines
	c.trial.Lines, err = c.unclaimedAdoptions(instances)
	if err != nil {
		return err
	}
	processed := make([][]configuredEarning, len(instances))
	month, err := time.Parse("2006-01", c.trial.Month)
	if err != nil {
		return err
	}
	for i, instance := range instances {
		item, rule, window := instance.element, instance.rule, instance.window
		records, application, err := c.applicableInputs(window, item)
		if err != nil {
			return err
		}
		c.stopped = c.stopped || len(application.Stops) > 0
		applies := rule.AppliesIn(int(month.Month()))
		if err = c.recordDecisions(window, item, application, applies); err != nil {
			return err
		}
		ordinary, err := c.instanceEarnings(instance, applies, records, application, processed)
		if err != nil {
			return err
		}
		processed[i] = ordinary
		for j := range ordinary {
			ordinary[j].position = len(c.trial.Lines) + 1
			c.trial.Lines = append(c.trial.Lines, ordinary[j].line)
		}
	}
	return nil
}

// Both the trial and a read-only check of an unresolved basis must use
// the same effective sources, pricing, slices and rounded amounts.
func (c *configuredTrial) instanceEarnings(instance calculationInstance, applies bool, records map[string]onceInputRecord, application d.InputApplication, processed [][]configuredEarning) ([]configuredEarning, error) {
	item, rule, window := instance.element, instance.rule, instance.window
	earlier := make(map[string][]configuredEarning, len(instance.bases))
	for element, index := range instance.bases {
		earlier[element] = processed[index]
	}
	var err error
	var ordinary []configuredEarning
	if applies {
		if rule.Method == d.AdoptedAmount {
			ordinary, err = c.adoptedEarnings(window, item, application)
		} else {
			ordinary, err = c.ordinaryEarnings(window, item, rule, application, earlier)
		}
		if err != nil {
			return nil, err
		}
	}
	for _, input := range application.Applied {
		line, err := recordEarning(window, item, records[input.ID])
		if err != nil {
			return nil, err
		}
		ordinary = append(ordinary, line)
	}
	return ordinary, nil
}

func (c *configuredTrial) applicableInputs(window trialProgramWindow, item p.CalculationElement) (map[string]onceInputRecord, d.InputApplication, error) {
	records := map[string]onceInputRecord{}
	var occurrences []d.InputOccurrence
	unavailable := make(map[string]bool)
	for _, input := range c.inputs {
		if input.Target.Element != item.ID || input.Target.Calendar != window.parts[0].basis.Calendar.ID {
			continue
		}
		if input.Directive == string(d.StopInput) {
			stops, err := c.stopOccurrences(window.parts, item, input)
			if err != nil {
				return nil, d.InputApplication{}, err
			}
			occurrences = append(occurrences, stops...)
			continue
		}
		part, found := configuredMemberAt(window.parts, input.Target.BusinessAt)
		if !found {
			continue
		}
		valid, payerRule, err := c.elementPermission(part, item, true, input.Target.BusinessAt, input.OverrideTarget)
		if err != nil {
			return nil, d.InputApplication{}, err
		}
		if !valid {
			continue
		}
		input.payerRule = payerRule
		actual := input.window
		if item.Method == string(d.AdoptedAmount) && input.Directive == string(d.OverrideInput) {
			sources, err := c.calculationSources(item.SourceComponent)
			if err != nil {
				return nil, d.InputApplication{}, err
			}
			var source *comp.Delivery
			actual, source = currentAdoptedOverride(sources, input.OverrideTarget, input.Target.BusinessAt, input.window)
			if source == nil {
				// A STOP can suppress the input before it needs an amount.
				unavailable[input.ID] = true
			} else if source.Purpose == comp.AllowancePurpose {
				input.overriddenAllowance = source.Effective.Revision
			}
		}
		records[input.ID] = input
		occurrences = append(occurrences, d.InputOccurrence{ID: input.ID, Revision: input.Revision, BusinessAt: input.Target.BusinessAt,
			Directive: d.InputDirective(input.Directive), Window: actual, OverrideTarget: input.OverrideTarget})
	}
	application, err := d.ApplyInputDirectives(occurrences)
	if err != nil {
		return nil, d.InputApplication{}, err
	}
	for i, input := range application.Applied {
		if input.Directive != d.OverrideInput {
			continue
		}
		if item.Method != string(d.AdoptedAmount) {
			if window.instance != "" {
				original := records[input.ID]
				original.scope, err = c.store.inputAttributions(c.ctx, c.unit, original.Revision)
				if err != nil {
					return nil, d.InputApplication{}, err
				}
				if _, ok := window.retainedOverride(original); !ok {
					return nil, d.InputApplication{}, conflict("一次覆盖所指的普通计算实例已变化，请核对原输入")
				}
				// Only the calculation uses the joined ID. Keep the accepted
				// window for suppression, decisions and the input original.
				application.Applied[i].OverrideTarget = window.instance
			}
			continue
		}
		if unavailable[input.ID] {
			return nil, d.InputApplication{}, conflict("一次覆盖所指的工资采用原件已变化，请核对原输入")
		}
	}
	if item.Method == string(d.AdoptedAmount) {
		if err := c.checkAdoptedSources(window, item, application); err != nil {
			return nil, d.InputApplication{}, err
		}
	}
	return records, application, nil
}

func (c *configuredTrial) stopOccurrences(parts []memberWindow, item p.CalculationElement, input onceInputRecord) ([]d.InputOccurrence, error) {
	var stops []d.InputOccurrence
	for _, part := range parts {
		span := f.Period{From: max(part.span.From, input.window.From), Until: min(part.span.Until, input.window.Until)}
		if !span.Valid() || slices.Contains(part.basis.Calendar.ExcludedElements, item.ID) {
			continue
		}
		eligible, err := c.calculationEligibility(part, item, "")
		if err != nil {
			return nil, err
		}
		cuts := eligibilityCuts(eligible)
		if len(eligible) != 1 || eligible[0] != part.span {
			rows, err := c.unit.tx.Query(c.ctx, `SELECT lower(period)::text FROM payroll.calculation_payer_period
WHERE instance_id=$1 AND payer_id=$2 AND lower(period)>$3::date AND lower(period)<$4::date`,
				c.store.Instance, part.basis.Group.Employer, span.From, span.Until)
			if err != nil {
				return nil, err
			}
			payerCuts, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return nil, err
			}
			cuts = append(cuts, payerCuts...)
		}
		for _, covered := range span.Split(cuts) {
			allowed, err := c.elementPermits(part, item, true, covered.From, "")
			if err != nil {
				return nil, err
			}
			if allowed {
				stops = append(stops, d.InputOccurrence{ID: input.ID, Revision: input.Revision, Directive: d.StopInput,
					BusinessAt: covered.From, Window: covered})
			}
		}
	}
	return stops, nil
}

func configuredMemberAt(parts []memberWindow, day string) (memberWindow, bool) {
	if i := slices.IndexFunc(parts, func(part memberWindow) bool { return part.span.Includes(day) }); i >= 0 {
		return parts[i], true
	}
	return memberWindow{}, false
}

func (c *configuredTrial) elementPermits(part memberWindow, item p.CalculationElement, once bool, day, overrideTarget string) (bool, error) {
	allowed, _, err := c.elementPermission(part, item, once, day, overrideTarget)
	return allowed, err
}

// Only an otherwise ineligible once input can use a payer override. Keep
// that dependency identical for calculation and subsequent status checks.
func (c *configuredTrial) elementPermission(part memberWindow, item p.CalculationElement, once bool, day, overrideTarget string) (bool, string, error) {
	if slices.Contains(part.basis.Calendar.ExcludedElements, item.ID) {
		return false, "", nil
	}
	eligible, err := c.calculationEligibility(part, item, overrideTarget)
	if err != nil {
		return false, "", err
	}
	if includesCalculationDay(eligible, day) {
		return true, "", nil
	}
	if !once {
		return false, "", nil
	}
	option, err := c.store.payerOptionAt(c.ctx, c.unit, part.basis.Group.Employer, day)
	return option.EligibilityOverride, option.Revision, err
}

func (c *configuredTrial) calculationEligibility(part memberWindow, item p.CalculationElement, overrideTarget string) ([]f.Period, error) {
	if part.allows(cmp.Or(item.SourceComponent, item.ID)) {
		return []f.Period{part.span}, nil
	}
	if item.SourceComponent == "" {
		return nil, nil
	}
	sources, err := c.calculationSources(item.SourceComponent)
	if err != nil {
		return nil, err
	}
	var eligible []f.Period
	for _, input := range sources {
		if input.Delivery.Purpose != comp.BasePayPurpose || overrideTarget != "" && overrideTarget != adoptedInstance(input.Delivery.Effective.ID) {
			continue
		}
		span := f.Period{From: max(part.span.From, input.Period.From), Until: part.span.Until}
		if input.Period.Until != "" {
			span.Until = min(span.Until, input.Period.Until)
		}
		if span.Valid() {
			eligible = append(eligible, span)
		}
	}
	return eligible, nil
}

func (c *configuredTrial) calculationSources(component string) ([]comp.PeriodDelivery, error) {
	if c.publishedSources == nil {
		inputs, err := c.store.Feed.PeriodDeliveries(c.ctx, c.period, comp.DeliverySelection{Assignment: c.assignment})
		if err != nil {
			return nil, err
		}
		c.publishedSources = make(map[string][]comp.PeriodDelivery)
		for _, input := range inputs {
			if quote := input.Delivery.Effective; quote != nil && (input.Delivery.Purpose == comp.BasePayPurpose || input.Delivery.Purpose == comp.AllowancePurpose) {
				c.publishedSources[quote.Component] = append(c.publishedSources[quote.Component], input)
			}
		}
	}
	return c.publishedSources[component], nil
}

func eligibilityCuts(eligible []f.Period) []string {
	var cuts []string
	for _, span := range eligible {
		cuts = append(cuts, span.From, span.Until)
	}
	return cuts
}

func includesCalculationDay(spans []f.Period, day string) bool {
	return slices.ContainsFunc(spans, func(span f.Period) bool { return span.Includes(day) })
}

func needsUnroundedBasis(rule d.CalculationRule) bool {
	return rule.Minimum != nil || rule.Maximum != nil || rule.Rounding != nil && rule.Rounding.Stage == d.RoundFullValue
}

func needsOriginalBasis(ref p.CalculationReference, useUnrounded bool) bool {
	return ref.Scope == string(d.FullPeriodBasis) || useUnrounded
}

// Multiple awards may remain payable together for the whole period.
// Each original and mapping must cover it exactly, without a gap or
// overlap. A replacement in the middle of the period cannot do that.
func fullAdoptedPeriods(entries []configuredEarning, period f.Period) bool {
	type original struct{ award, revision, adoption, mapping string }
	spans := make(map[original][]f.Period)
	for i := range entries {
		line := &entries[i].line
		if line.Award == "" && line.Adoption == "" {
			continue
		}
		key := original{line.Award, line.Revision, line.Adoption, line.Mapping.Revision}
		spans[key] = append(spans[key], line.Period)
	}
	for _, parts := range spans {
		slices.SortFunc(parts, func(a, b f.Period) int { return cmp.Compare(a.From, b.From) })
		cursor := period.From
		for _, part := range parts {
			if part.From != cursor || part.Until <= part.From {
				return false
			}
			cursor = part.Until
		}
		if cursor != period.Until {
			return false
		}
	}
	return true
}

// A revision of an unrelated element can split a single full-month
// instance into several rows. Prove the common basis once, without
// joining an actual change of payer, membership, source or application.
func (c *configuredTrial) completeDatedBasis(window trialProgramWindow, item p.CalculationElement, rule d.CalculationRule, application d.InputApplication, earlier map[string][]configuredEarning, periodShare *big.Rat) (*configuredBasis, error) {
	if rule.Method != d.PercentageOfBasis || !needsUnroundedBasis(rule) || len(window.parts) < 2 || instancePeriod(window.parts) != c.period {
		return nil, nil
	}
	first := window.parts[0]
	cursor := c.period.From
	for _, part := range window.parts {
		if part.span.From != cursor || !reflect.DeepEqual(part.basis, first.basis) || part.override != first.override || !part.allows(item.ID) {
			return nil, nil
		}
		cursor = part.span.Until
	}
	if spans := application.OrdinaryWindows(window.instance, c.period); len(spans) != 1 || spans[0] != c.period {
		return nil, nil
	}
	if item.Proration == "CALENDAR" {
		cal := first.basis.Calendar
		if cal.Denominator <= 0 || coveredDays(cal.Days, c.period) != cal.Denominator {
			return nil, nil
		}
	}
	dated := false
	for _, ref := range item.Bases {
		entries := earlier[ref.Element]
		if !fullAdoptedPeriods(entries, c.period) {
			return nil, nil
		}
		for i := range entries {
			entry := &entries[i]
			if entry.line.Calculation.InputRevision != "" || len(entry.assigned) > 0 {
				dated = true
			}
		}
	}
	if !dated {
		return nil, nil
	}
	whole := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: big.NewRat(1, 1)}}
	if err := c.processedBasis(item, c.period, earlier, &whole, periodShare, true); err != nil {
		return nil, err
	}
	if whole.fullInputs.Sign() == 0 {
		return nil, nil
	}
	if _, err := rule.Evaluate(whole.CalculationBasis); err != nil {
		return nil, err
	}
	return &whole, nil
}

// Keep the actual dates in this slice. An already covered ordinary
// amount must still agree with the proven full amount and denominator.
func (basis *configuredBasis) useCompleteBasis(whole *configuredBasis) error {
	if basis.PartAmount != nil {
		expected := new(big.Rat).Sub(whole.FullAmount, &whole.fullInputs)
		expected.Mul(expected, basis.Coverage)
		for _, input := range basis.assigned {
			expected.Add(expected, input.amount)
		}
		if expected.Cmp(basis.PartAmount) != 0 {
			return conflict("待核可用于完整期计算的基准及覆盖")
		}
	}
	basis.FullAmount = whole.FullAmount
	basis.fullInputs.Set(&whole.fullInputs)
	basis.PartAmount = nil
	return nil
}

func (c *configuredTrial) ordinaryEarnings(window trialProgramWindow, item p.CalculationElement, rule d.CalculationRule, application d.InputApplication, earlier map[string][]configuredEarning) ([]configuredEarning, error) {
	instance := window.instance
	var exact []*big.Rat
	var out []configuredEarning
	var denominator int
	for _, member := range window.parts {
		denominator += civilDays(member.span)
	}
	basisCuts := calculationBasisCuts(item, earlier)
	var periodShare *big.Rat
	if item.Proration == "NONE" && len(item.Bases) > 0 {
		var err error
		periodShare, err = weightedMemberShare(window.parts, denominator)
		if err != nil {
			return nil, err
		}
	}
	useUnrounded := needsUnroundedBasis(rule)
	whole, err := c.completeDatedBasis(window, item, rule, application, earlier, periodShare)
	if err != nil {
		return nil, err
	}
	for _, member := range window.parts {
		valid, err := c.elementPermits(member, item, false, member.span.From, "")
		if err != nil {
			return nil, err
		}
		if !valid {
			continue
		}
		var payable []f.Period
		for _, span := range application.OrdinaryWindows(instance, member.span) {
			payable = append(payable, span.Split(basisCuts)...)
		}
		for _, span := range payable {
			covered := civilDays(span)
			base := denominator
			if item.Proration == "CALENDAR" {
				covered = coveredDays(member.basis.Calendar.Days, span)
				base = member.basis.Calendar.Denominator
			}
			if base <= 0 || covered > base {
				return nil, conflict("实际计薪日历覆盖无法确定")
			}
			basis := configuredBasis{CalculationBasis: d.CalculationBasis{Coverage: big.NewRat(int64(covered), int64(base))}}
			timeBasis, err := c.ruleBasis(item, span, earlier, &basis, periodShare, useUnrounded)
			if err != nil {
				return nil, err
			}
			basisSpan := span
			if whole != nil {
				if err := basis.useCompleteBasis(whole); err != nil {
					return nil, err
				}
				basisSpan = c.period
			}
			val, full, err := basis.evaluate(rule)
			if err != nil {
				return nil, err
			}
			exact = append(exact, val)
			trace := calculationTrace(window.program, item, instance, basis.CalculationBasis, val)
			trace.ProgramRevision = member.calculationRevision
			trace.BasisOriginalLines = calculationBasisLines(item, basisSpan, earlier)
			label := window.elementLabel(member, item)
			line := p.Line{ResultItem: label.Code, ResultName: label.Name, Component: item.ID, Currency: "CNY", Unit: label.Unit,
				Covered: covered, Period: span, Member: &member.basis, Time: timeBasis, Calculation: &trace, Applied: []string{}}
			out = append(out, configuredEarning{line: line, fullAmount: full, proration: item.Proration,
				assigned: scaledBasisAmounts(basis.assigned, rule.Percent), distributed: scaledBasisAmounts(basis.distributed, rule.Percent),
				undatedQuantity: basis.undatedQuantity})
		}
	}
	values, err := d.RoundCalculationSlices(rule.Rounding, exact)
	if err != nil {
		return nil, err
	}
	preceding := new(big.Rat)
	for i, val := range values {
		share, ok := new(big.Rat).SetString(out[i].line.Member.Percent)
		if !ok {
			return nil, conflict("实际计薪归组比例不可用")
		}
		amount := new(big.Rat).Mul(val, share)
		amount.Quo(amount, big.NewRat(100, 1))
		out[i].amount = val
		if rule.Rounding != nil && rule.Rounding.Stage == d.RoundCoveredValue {
			out[i].coveredRounding = rule.Rounding
			out[i].precedingUnrounded = new(big.Rat).Set(preceding)
			preceding.Add(preceding, exact[i])
		}
		out[i].line.Exact = amount.RatString()
		out[i].line.DisplayAmount = amount.FloatString(2)
	}
	return out, nil
}

func (basis *configuredBasis) evaluate(rule d.CalculationRule) (*big.Rat, *big.Rat, error) {
	// Validate the original full basis and any required common coverage
	// before allocating a linear result to the days on which it was earned.
	val, err := rule.Evaluate(basis.CalculationBasis)
	if err != nil {
		return nil, nil, err
	}
	fullBasis := basis.CalculationBasis
	fullBasis.Coverage, fullBasis.PartAmount, fullBasis.Quantity = nil, nil, basis.FullQuantity
	if basis.fullInputs.Sign() != 0 {
		if linear, ok := rule.UnchangedPercentage(basis.FullAmount); ok {
			// The trace keeps the entire pre-limit basis for replay. Later
			// full-period references need just its ordinary portion plus the
			// exact inputs falling within their own dates.
			fullBasis.FullAmount = new(big.Rat).Sub(basis.FullAmount, &basis.fullInputs)
			if fullBasis.FullAmount.Sign() < 0 {
				return nil, nil, conflict("待核实际工资基准")
			}
			basis.PartAmount = new(big.Rat).Mul(fullBasis.FullAmount, basis.Coverage)
			for _, v := range basis.assigned {
				basis.PartAmount.Add(basis.PartAmount, v.amount)
			}
			rule = linear
			val, err = rule.Evaluate(basis.CalculationBasis)
			if err != nil {
				return nil, nil, err
			}
		} else {
			// A changed full value remains one amount allocated by coverage.
			basis.assigned, basis.distributed = nil, nil
		}
	}
	full, err := rule.Evaluate(fullBasis)
	if err != nil {
		full = nil
	}
	return val, full, nil
}

func scaledBasisAmounts(values []datedBasisAmount, percent *big.Rat) []datedBasisAmount {
	for i, value := range values {
		amount := new(big.Rat).Mul(value.amount, percent)
		values[i].amount = amount.Quo(amount, big.NewRat(100, 1))
	}
	return values
}

func calculationBasisLines(item p.CalculationElement, span f.Period, earlier map[string][]configuredEarning) []int {
	var positions []int
	for _, reference := range item.Bases {
		for _, entry := range earlier[reference.Element] {
			if item.Proration == "NONE" || entry.line.Period.Overlaps(span) {
				positions = append(positions, entry.position)
			}
		}
	}
	slices.Sort(positions)
	return slices.Compact(positions)
}

func calculationBasisCuts(item p.CalculationElement, earlier map[string][]configuredEarning) []string {
	if item.Proration != "CALENDAR" {
		return nil
	}
	var cuts []string
	for _, reference := range item.Bases {
		for _, entry := range earlier[reference.Element] {
			if entry.line.Calculation.InputRevision == "" {
				cuts = append(cuts, entry.line.From, entry.line.Until)
			}
		}
	}
	return cuts
}

func weightedMemberShare(parts []memberWindow, denominator int) (*big.Rat, error) {
	if denominator <= 0 {
		return nil, conflict("实际计薪日历覆盖无法确定")
	}
	weighted := new(big.Rat)
	for _, member := range parts {
		share, ok := new(big.Rat).SetString(member.basis.Percent)
		if !ok || share.Sign() <= 0 {
			return nil, conflict("实际计薪归组比例不可用")
		}
		weighted.Add(weighted, share.Mul(share, big.NewRat(int64(civilDays(member.span)), int64(denominator))))
	}
	return weighted.Quo(weighted, big.NewRat(100, 1)), nil
}

func civilDays(period f.Period) int {
	first, _ := time.Parse(time.DateOnly, period.From)
	last, _ := time.Parse(time.DateOnly, period.Until)
	return int(last.Sub(first).Hours() / 24)
}

func (c *configuredTrial) ruleBasis(item p.CalculationElement, span f.Period, earlier map[string][]configuredEarning, basis *configuredBasis, periodShare *big.Rat, useUnrounded bool) (*p.TimeBasis, error) {
	if item.QuantityKind != "" {
		record := c.absence.Publication
		if item.QuantityKind == "attendance" {
			var err error
			record, err = c.requireAttendance()
			if err != nil {
				return nil, err
			}
			c.trial.AttendanceRevision = record.Revision
		}
		if record == nil {
			message, err := c.store.absenceQuantityIssue(c.ctx, c.unit, c.trial.Assignment, c.trial.Month, c.absence)
			if err != nil {
				return nil, err
			}
			return nil, conflict(message)
		}
		quantity, issue := attendanceDays(record, span, c.period)
		if issue != "" {
			message, err := c.store.timeIssue(c.ctx, c.unit, c.trial.Assignment, c.trial.Month, item.QuantityKind, record.Revision, issue)
			if err != nil {
				return nil, err
			}
			return nil, conflict(message)
		}
		basis.FullQuantity, basis.Quantity = big.NewRat(int64(record.Days), 1), big.NewRat(int64(quantity), 1)
		return c.timeBasis(record)
	}
	return nil, c.processedBasis(item, span, earlier, basis, periodShare, useUnrounded)
}

func (c *configuredTrial) timeBasis(record *w.Publication) (*p.TimeBasis, error) {
	if c.checkingBasis {
		return &p.TimeBasis{Revision: record.Revision, Kind: record.Kind, Days: record.Days}, nil
	}
	return c.store.adoptTime(c.ctx, c.unit, record)
}

func (c *configuredTrial) requireAttendance() (*w.Publication, error) {
	if c.attendance != nil {
		return c.attendance, nil
	}
	record, issue, err := c.store.currentAttendance(c.ctx, c.unit, c.trial.Assignment, c.trial.Month, c.absence)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, conflict(issue)
	}
	c.attendance = record
	return record, nil
}

func (c *configuredTrial) processedBasis(item p.CalculationElement, span f.Period, earlier map[string][]configuredEarning, basis *configuredBasis, periodShare *big.Rat, useUnrounded bool) error {
	if len(item.Bases) == 0 {
		return nil
	}
	basis.FullAmount = new(big.Rat)
	partAmount := new(big.Rat)
	assignedAmount := new(big.Rat)
	requiresPart := false
	known := true
	for _, ref := range item.Bases {
		entries := earlier[ref.Element]
		// Check the preceding instance before looking at individual slices.
		// A dated addition on the 20th proves zero for the first half,
		// but an entirely absent source cannot justify a full-period floor.
		if len(entries) == 0 && needsOriginalBasis(ref, useUnrounded) {
			return conflict("待核实际工资基准，缺少前序项目原件")
		}
		amount, err := c.fullPrecedingBasis(entries, span, periodShare, useUnrounded)
		if err != nil {
			return err
		}
		known = known && amount.proven
		basis.FullAmount.Add(basis.FullAmount, amount.ordinary)
		basis.fullInputs.Add(&basis.fullInputs, &amount.fullInputs)
		dates := amount.assigned
		var part big.Rat
		if ref.Scope == string(d.CoveredBasis) {
			requiresPart = true
			dates = nil
			for _, entry := range entries {
				value, err := c.coveredBasis(entry, span, useUnrounded)
				if err != nil {
					return err
				}
				part.Add(&part, value.amount)
				dates = append(dates, value.assigned...)
				basis.undatedQuantity = basis.undatedQuantity || value.undatedQuantity
				if !useUnrounded {
					basis.distributed = append(basis.distributed, value.distributed...)
				}
			}
		} else if !amount.proven {
			return conflict("待核实际工资基准")
		}
		assigned := new(big.Rat)
		for _, value := range dates {
			assigned.Add(assigned, value.amount)
		}
		if periodShare == nil {
			assignedAmount.Add(assignedAmount, assigned)
		}
		basis.assigned = append(basis.assigned, dates...)
		if ref.Scope != string(d.CoveredBasis) {
			basis.distributed = append(basis.distributed, dates...)
			part.Mul(amount.ordinary, basis.Coverage)
			// For a weighted, full-precision reference the original amount
			// already includes every input. Check the full rule first.
			if periodShare == nil || !useUnrounded {
				requiresPart = requiresPart || assigned.Sign() != 0
				part.Add(&part, assigned)
			}
		} else if useUnrounded {
			basis.distributed = append(basis.distributed, dates...)
		}
		partAmount.Add(partAmount, &part)
	}
	if requiresPart {
		basis.PartAmount = partAmount
	}
	if !known {
		basis.FullAmount = nil
	}
	if known && useUnrounded && assignedAmount.Sign() != 0 {
		if basis.Coverage.Cmp(big.NewRat(1, 1)) == 0 {
			basis.FullAmount.Add(basis.FullAmount, assignedAmount)
			basis.fullInputs.Set(assignedAmount)
		} else {
			basis.FullAmount = nil
		}
	}
	return nil
}

type precedingAmounts struct {
	ordinary   *big.Rat
	fullInputs big.Rat
	assigned   []datedBasisAmount
	proven     bool
}

func (c *configuredTrial) fullPrecedingBasis(entries []configuredEarning, span f.Period, periodShare *big.Rat, useUnrounded bool) (precedingAmounts, error) {
	out := precedingAmounts{ordinary: new(big.Rat), proven: true}
	if periodShare != nil {
		for _, entry := range entries {
			amount, ok := new(big.Rat).SetString(entry.line.Exact)
			if !ok {
				return out, conflict("前序工资金额不可读")
			}
			if useUnrounded {
				raw, err := unroundedBasisAmount(entry)
				if err != nil {
					return out, err
				}
				share, ok := new(big.Rat).SetString(entry.line.Member.Percent)
				if !ok || share.Sign() <= 0 {
					return out, conflict("实际计薪归组比例不可用")
				}
				share.Quo(share, big.NewRat(100, 1))
				amount.Mul(raw, share)
				dates := entry.assigned
				if entry.line.Calculation.InputRevision != "" {
					dates = []datedBasisAmount{{businessAt: entry.line.From, amount: raw}}
				}
				for _, dated := range dates {
					out.fullInputs.Add(&out.fullInputs, new(big.Rat).Mul(dated.amount, share))
					if span.Includes(dated.businessAt) {
						out.assigned = append(out.assigned, dated)
					}
				}
			} else if entry.line.Calculation.InputRevision != "" || len(entry.assigned) != 0 {
				// Only ordinary pay is spread over the weighted period.
				// A paid input keeps its date and that day's member share,
				// including when it arrived through a rounded percentage.
				paid, err := c.coveredBasis(entry, entry.line.Period, false)
				if err != nil {
					return out, err
				}
				share, ok := new(big.Rat).SetString(entry.line.Member.Percent)
				if !ok || share.Sign() <= 0 {
					return out, conflict("实际计薪归组比例不可用")
				}
				share.Quo(share, big.NewRat(100, 1))
				for _, dated := range paid.assigned {
					amount.Sub(amount, new(big.Rat).Mul(dated.amount, share))
					if span.Includes(dated.businessAt) {
						out.assigned = append(out.assigned, dated)
					}
				}
			}
			out.ordinary.Add(out.ordinary, amount)
		}
		// Spread the already assigned earnings over the same weighting that the
		// dependent rule will apply, including a change in the period's shares.
		out.ordinary.Quo(out.ordinary, periodShare)
		out.fullInputs.Quo(&out.fullInputs, periodShare)
		return out, nil
	}
	fullByInstance := make(map[string]*big.Rat)
	for _, entry := range entries {
		if !entry.line.Period.Overlaps(span) {
			continue
		}
		trace := entry.line.Calculation
		if trace.InputRevision != "" {
			out.assigned = append(out.assigned, datedBasisAmount{businessAt: entry.line.From, amount: entry.amount})
			continue
		}
		if len(entry.assigned) > 0 && entry.coveredRounding != nil && !useUnrounded {
			paid, err := c.coveredBasis(entry, span, false)
			if err != nil {
				return out, err
			}
			out.assigned = append(out.assigned, paid.assigned...)
		} else {
			for _, value := range entry.assigned {
				if span.Includes(value.businessAt) {
					out.assigned = append(out.assigned, value)
				}
			}
		}
		fullAmount := entry.fullAmount
		if fullAmount != nil && entry.coveredRounding != nil && !useUnrounded {
			var err error
			fullAmount, err = c.paidOrdinaryFullBasis(entries, entry)
			if err != nil {
				return out, err
			}
		}
		if fullAmount == nil {
			out.proven = false
		} else if full := fullByInstance[trace.Instance]; full != nil && full.Cmp(fullAmount) != 0 {
			out.proven = false
		} else {
			fullByInstance[trace.Instance] = fullAmount
		}
	}
	for _, full := range fullByInstance {
		out.ordinary.Add(out.ordinary, full)
	}
	return out, nil
}

func (c *configuredTrial) paidOrdinaryFullBasis(entries []configuredEarning, selected configuredEarning) (*big.Rat, error) {
	paid, coverage := new(big.Rat), new(big.Rat)
	for _, entry := range entries {
		trace := entry.line.Calculation
		if trace.Instance != selected.line.Calculation.Instance || entry.coveredRounding == nil || entry.fullAmount == nil ||
			entry.fullAmount.Cmp(selected.fullAmount) != 0 {
			continue
		}
		fraction, ok := new(big.Rat).SetString(trace.Coverage)
		if !ok {
			return nil, conflict("待核前序工资覆盖期间")
		}
		if entry.line.Time != nil {
			part, partOK := new(big.Rat).SetString(trace.Quantity)
			full, fullOK := new(big.Rat).SetString(trace.FullQuantity)
			if !partOK || !fullOK {
				return nil, conflict("待核前序工资确认量")
			}
			fraction.SetInt64(0)
			if full.Sign() > 0 {
				fraction.Quo(part, full)
			}
		}
		piece, err := c.coveredBasis(entry, entry.line.Period, false)
		if err != nil {
			return nil, err
		}
		paid.Add(paid, piece.amount)
		for _, input := range piece.assigned {
			paid.Sub(paid, input.amount)
		}
		coverage.Add(coverage, fraction)
	}
	if coverage.Sign() == 0 {
		return selected.fullAmount, nil
	}
	return paid.Quo(paid, coverage), nil
}

type coveredBasisAmount struct {
	amount          *big.Rat
	assigned        []datedBasisAmount
	distributed     []datedBasisAmount
	undatedQuantity bool
}

func (c *configuredTrial) coveredBasis(entry configuredEarning, target f.Period, useUnrounded bool) (coveredBasisAmount, error) {
	original := entry.line.Period
	part := f.Period{From: max(original.From, target.From), Until: min(original.Until, target.Until)}
	if !part.Valid() {
		return coveredBasisAmount{amount: new(big.Rat)}, nil
	}
	amount := entry.amount
	if entry.undatedQuantity && part != original && amount.Sign() != 0 {
		return coveredBasisAmount{}, conflict("计薪依据待核")
	}
	rounding := entry.coveredRounding
	if useUnrounded {
		rounding = nil
		var err error
		amount, err = unroundedBasisAmount(entry)
		if err != nil {
			return coveredBasisAmount{}, err
		}
	}
	if entry.line.Calculation.InputRevision != "" {
		value := datedBasisAmount{businessAt: original.From, amount: amount}
		return coveredBasisAmount{amount: amount, assigned: []datedBasisAmount{value}, distributed: []datedBasisAmount{value}}, nil
	}
	if entry.line.Time == nil && len(entry.distributed) == 0 && len(entry.assigned) == 0 && rounding == nil && (part == original || amount.Sign() == 0) {
		return coveredBasisAmount{amount: amount, undatedQuantity: entry.undatedQuantity}, nil
	}
	raw := amount
	if rounding != nil {
		var err error
		raw, err = unroundedBasisAmount(entry)
		if err != nil {
			return coveredBasisAmount{}, err
		}
	}
	count := civilDays
	if entry.line.Time != nil {
		record := c.absence.Publication
		if entry.line.Time.Kind == "attendance" {
			record = c.attendance
		}
		if record == nil {
			original, err := c.store.worktimeOrigin(c.ctx, c.trial.Assignment, c.trial.Month, entry.line.Time.Kind, entry.line.Time.Revision)
			if err != nil {
				return coveredBasisAmount{}, err
			}
			record = &original
		}
		if record == nil || len(record.Dates) == 0 {
			quantity := entry.line.Calculation.Quantity
			zero := quantity == "0" || quantity == "" && entry.line.Time.Days == 0
			if part == original || zero {
				return coveredBasisAmount{amount: amount, undatedQuantity: !zero}, nil
			}
			return coveredBasisAmount{}, conflict("计薪依据待核")
		}
		count = func(period f.Period) int { return coveredDays(record.Dates, period) }
	} else if entry.proration == "CALENDAR" {
		days := entry.line.Member.Calendar.Days
		count = func(period f.Period) int { return coveredDays(days, period) }
	}
	ordinary := new(big.Rat).Set(raw)
	daily := entry.distributed
	if len(daily) == 0 {
		daily = entry.assigned
	}
	byDate := make(map[string]*big.Rat, len(daily))
	var dates []string
	for _, value := range daily {
		ordinary.Sub(ordinary, value.amount)
		if byDate[value.businessAt] == nil {
			byDate[value.businessAt] = new(big.Rat)
			dates = append(dates, value.businessAt)
		}
		sum := byDate[value.businessAt]
		sum.Add(sum, value.amount)
	}
	slices.Sort(dates)
	denominator := count(original)
	if denominator == 0 && ordinary.Sign() != 0 {
		return coveredBasisAmount{}, conflict("计薪依据待核")
	}
	prefix := func(day, ordinaryUntil string) *big.Rat {
		value := new(big.Rat)
		if denominator > 0 {
			days := count(f.Period{From: original.From, Until: ordinaryUntil})
			value.Mul(ordinary, big.NewRat(int64(days), int64(denominator)))
		}
		for _, date := range dates {
			if date >= day {
				break
			}
			value.Add(value, byDate[date])
		}
		return value
	}
	applied := func(before, value *big.Rat) (*big.Rat, error) {
		if rounding == nil {
			return value, nil
		}
		// Preserve the previous instance's accumulated rounding across
		// both periods, including when their technical boundaries differ.
		before.Add(before, entry.precedingUnrounded)
		values, err := d.RoundCalculationSlices(rounding, []*big.Rat{before, value})
		if err != nil {
			return nil, err
		}
		return values[1], nil
	}
	before := prefix(part.From, part.From)
	segment := prefix(part.Until, part.Until)
	value, err := applied(before, segment.Sub(segment, before))
	if err != nil {
		return coveredBasisAmount{}, err
	}
	out := coveredBasisAmount{amount: value, undatedQuantity: entry.undatedQuantity}
	assignedByDate := make(map[string]*big.Rat, len(entry.assigned))
	for _, input := range entry.assigned {
		if !part.Includes(input.businessAt) {
			continue
		}
		if assignedByDate[input.businessAt] == nil {
			assignedByDate[input.businessAt] = new(big.Rat)
		}
		assignedByDate[input.businessAt].Add(assignedByDate[input.businessAt], input.amount)
	}
	for day := part.From; day < part.Until; day = dayPeriod(day).Until {
		until := dayPeriod(day).Until
		before := prefix(day, day)
		onDay := prefix(until, until)
		value, err := applied(before, onDay.Sub(onDay, before))
		if err != nil {
			return coveredBasisAmount{}, err
		}
		if value.Sign() != 0 {
			out.distributed = append(out.distributed, datedBasisAmount{businessAt: day, amount: value})
		}
		if assigned := assignedByDate[day]; assigned != nil {
			before := prefix(day, until)
			if scheduled := byDate[day]; scheduled != nil {
				before.Add(before, scheduled)
			}
			before.Sub(before, assigned)
			paid, err := applied(before, assigned)
			if err != nil {
				return coveredBasisAmount{}, err
			}
			out.assigned = append(out.assigned, datedBasisAmount{businessAt: day, amount: paid})
		}
	}
	return out, nil
}

func unroundedBasisAmount(entry configuredEarning) (*big.Rat, error) {
	trace := entry.line.Calculation
	// The award identifies the quoted source even in a read-only check
	// that has not adopted it. Its trace already includes the member share.
	if entry.line.Award != "" || entry.line.Adoption != "" || trace.InputRevision != "" {
		return entry.amount, nil
	}
	amount, ok := new(big.Rat).SetString(trace.Unrounded)
	if !ok {
		return nil, conflict("前序工资原精度不可读")
	}
	return amount, nil
}

func recordEarning(window trialProgramWindow, item p.CalculationElement, input onceInputRecord) (configuredEarning, error) {
	part, valid := configuredMemberAt(window.parts, input.Target.BusinessAt)
	if !valid {
		return configuredEarning{}, conflict("一次计薪输入的实际发薪归属已变化")
	}
	label := window.elementLabel(part, item)
	amount, err := onceInputValue(input.OnceInputData, label.Unit)
	if err != nil {
		return configuredEarning{}, err
	}
	trace := calculationTrace(window.program, item, input.ID, d.CalculationBasis{}, amount)
	trace.ProgramRevision = part.calculationRevision
	trace.InputRevision = input.Revision
	trace.OverriddenAllowance = input.overriddenAllowance
	share, ok := new(big.Rat).SetString(part.basis.Percent)
	if !ok || share.Sign() <= 0 {
		return configuredEarning{}, conflict("一次输入的实际计薪归组比例不可用")
	}
	// The once-only line is already assigned in full to its selected calendar.
	// Normalize it only for a later rule which will apply that same share.
	basisAmount := new(big.Rat).Mul(amount, big.NewRat(100, 1))
	basisAmount.Quo(basisAmount, share)
	return configuredEarning{amount: basisAmount, line: p.Line{Calculation: &trace, Period: dayPeriod(input.Target.BusinessAt), Member: &part.basis,
		Component: item.ID, ResultItem: label.Code, ResultName: label.Name, Currency: "CNY", Exact: amount.RatString(), DisplayAmount: amount.FloatString(2), Applied: []string{}}}, nil
}

func calculationTrace(program p.CalculationProgram, item p.CalculationElement, instance string, basis d.CalculationBasis, value *big.Rat) p.CalculationOriginal {
	raw := func(amount *big.Rat) string {
		if amount == nil {
			return ""
		}
		return amount.RatString()
	}
	return p.CalculationOriginal{ProgramRevision: program.Revision, Element: item.ID, Instance: instance,
		FullQuantity: raw(basis.FullQuantity), Quantity: raw(basis.Quantity), FullBasis: raw(basis.FullAmount),
		PartBasis: raw(basis.PartAmount), Coverage: raw(basis.Coverage), Unrounded: value.RatString()}
}
