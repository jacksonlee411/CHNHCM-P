//go:build localchannel || integration

package bootstrap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	bank "chnhcm.local/chnhcm/internal/contexts/payment/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

type channelOffice struct {
	Issuer string
	Key    ed25519.PublicKey
}
type channelDirectory struct {
	Instance          string
	Bank, Withholding channelOffice
}

type localStatement struct {
	Format, Instance, Issuer, Kind string
	Promise                        tax.LocalPromiseRef
	Credit                         *bank.LocalCredit
	Reversal                       *bank.LocalReversal
	Income                         *tax.IndependentIncome
}
type signedStatement struct {
	Statement localStatement
	Signature []byte
}

var invalidChannel = errors.New("本地渠道原件不符合受理条件")

// Round-tripping the fixed format also rejects omitted zero amounts,
// duplicate fields and alternate names that encoding/json would accept.
func readChannelValue[T any](raw []byte, out *T) bool {
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil || json.Unmarshal(raw, out) != nil {
		return false
	}
	canonical, err := json.Marshal(out)
	return err == nil && bytes.Equal(compact.Bytes(), canonical)
}

// Keep issuer identity inside the signed and persisted event number.
// The unqualified part is a single nonblank original reference.
func localEvent(issuer, event string) bool {
	owner, id, ok := strings.Cut(event, "/")
	return ok && owner == issuer && id != "" && strings.TrimSpace(id) == id && !strings.ContainsAny(id, "/\r\n\t")
}

func verifyLocalStatement(instance string, directory, document []byte) (localStatement, error) {
	var d channelDirectory
	var envelope signedStatement
	var empty localStatement
	if !f.ValidID(instance) || !readChannelValue(directory, &d) || !readChannelValue(document, &envelope) || d.Instance != instance ||
		!f.ValidID(d.Bank.Issuer) || !f.ValidID(d.Withholding.Issuer) || d.Bank.Issuer == d.Withholding.Issuer ||
		len(d.Bank.Key) != ed25519.PublicKeySize || len(d.Withholding.Key) != ed25519.PublicKeySize || bytes.Equal(d.Bank.Key, d.Withholding.Key) {
		return empty, invalidChannel
	}
	doc := envelope.Statement
	if doc.Format != "LOCAL_TEST-1" || doc.Instance != instance {
		return empty, invalidChannel
	}
	office := d.Bank
	ref := doc.Promise
	switch doc.Kind {
	case "credit":
		c := doc.Credit
		if c == nil || !localEvent(d.Bank.Issuer, c.Event) || doc.Income != nil || doc.Reversal != nil || c.Person != ref.Person || c.Period != ref.Period || c.Result != ref.Result {
			return empty, invalidChannel
		}
	case "reversal":
		c := doc.Reversal
		if c == nil || !localEvent(d.Bank.Issuer, c.Event) || doc.Income != nil || doc.Credit != nil || c.Person != ref.Person || c.Period != ref.Period || c.Result != ref.Result {
			return empty, invalidChannel
		}
	case "income":
		if doc.Income == nil || !localEvent(d.Withholding.Issuer, doc.Income.Event) ||
			!localEvent(d.Bank.Issuer, doc.Income.PaymentEvent) || doc.Credit != nil || doc.Reversal != nil || doc.Income.Person != ref.Person || doc.Income.Authority != ref.Authority || doc.Income.Result != ref.Result {
			return empty, invalidChannel
		}
		office = d.Withholding
	default:
		return empty, invalidChannel
	}
	payload, err := json.Marshal(doc)
	if err != nil || doc.Issuer != office.Issuer || !ed25519.Verify(office.Key, payload, envelope.Signature) {
		return empty, invalidChannel
	}
	return doc, nil
}

// ReceiveLocalStatement has no HTTP binding. Only the separately built
// channel administrator may supply a signed document to its own instance.
func ReceiveLocalStatement(ctx context.Context, pool *pgxpool.Pool, instance string, directory, document []byte) error {
	doc, err := verifyLocalStatement(instance, directory, document)
	if err != nil {
		return err
	}
	payments := &bank.Store{Instance: instance}
	taxes := &tax.RegularStore{Store: &tax.Store{Instance: instance}, Payments: payments}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		ctx := dbtx.With(ctx, tx)
		if doc.Income != nil {
			return taxes.AcceptLocalIncome(ctx, doc.Promise, *doc.Income)
		}
		if doc.Credit != nil {
			if err := taxes.CheckLocalPayment(ctx, doc.Promise, doc.Credit.PaidOn, doc.Credit.Lines); err != nil {
				return err
			}
			return payments.ImportLocalCredit(ctx, *doc.Credit)
		}
		if err := taxes.CheckLocalPayment(ctx, doc.Promise, doc.Reversal.PaidOn, nil); err != nil {
			return err
		}
		return payments.ImportLocalReversal(ctx, *doc.Reversal)
	})
}
