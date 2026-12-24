package geoarea

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/contexts/organization/application/submission"
	d "chnhcm.local/chnhcm/internal/contexts/organization/domain/geoarea"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
)

type CatalogPublication struct {
	CountryID, CountryCode, Version, Digest, ArchiveDigest string
	Count                                                  int
}
type Mapping struct {
	ID, Date string
	Origin   d.Origin
}

func catalogFields() []string {
	return []string{"code", "scheme", "nature", "level", "countryRegionId", "parentAreaId", "name", "effectiveDate", "operationType", "operationReason"}
}

func requireCatalog(ctx context.Context, u Unit) error {
	// This deployment command targets a known package. Report missing
	// authority separately from a missing business object or source.
	for _, action := range []string{"read", "history.read"} {
		if _, e := require(ctx, u, action, nil); e != nil {
			return e
		}
	}
	_, e := require(ctx, u, "create", catalogFields())
	return e
}

func (s Service) InitializeCatalog(ctx context.Context, c access.Credentials, p CatalogPublication, commands []org.GeoAreaCommand) error {
	ctx = submission.WithFixedCatalog(ctx)
	if p.Count != len(commands) || p.Count != map[string]int{"CN": 3209, "HK": 21, "TW": 390, "MO": 10}[p.CountryCode] || p.Count == 0 {
		return fault("M02_INVALID_INPUT", "", "区域目录包不完整")
	}
	expected := make([]Mapping, 0, len(commands))
	nodes := []d.Node{}
	byID := map[string]org.GeoAreaCommand{}
	for _, cmd := range commands {
		o := origin(cmd.Import.Origin)
		if cmd.Action != "CREATE" || o.CountryID != p.CountryID || o.CountryCode != p.CountryCode || o.PackageDigest != p.Digest || o.ArchiveDigest != p.ArchiveDigest || o.PackageVersion != p.Version || cmd.Import.EffectiveDate != foundation.DefaultEffectiveDate {
			return fault("M02_INVALID_INPUT", "", "区域目录来源不一致")
		}
		nodes = append(nodes, d.Node{ID: cmd.Import.ID, EffectiveDate: cmd.Import.EffectiveDate, Structure: o.Structure})
		byID[cmd.Import.ID] = cmd
		expected = append(expected, Mapping{ID: cmd.Import.ID, Date: cmd.Import.EffectiveDate, Origin: o})
	}
	order, e := d.ValidateTree(nodes)
	if e != nil {
		return e
	}
	complete := false
	existing := []Mapping{}
	if e = s.read(ctx, c, func(u Unit) error {
		if e := requireCatalog(ctx, u); e != nil {
			return e
		}
		var e error
		complete, e = u.CatalogComplete(ctx, p)
		if e != nil || complete {
			return e
		}
		existing, e = u.Mappings(ctx, p.CountryID)
		return e
	}); e != nil || complete {
		return e
	}
	want := map[string]Mapping{}
	for _, m := range expected {
		want[m.ID] = m
	}
	seen := map[string]bool{}
	for _, m := range existing {
		if want[m.ID] != m {
			return fault("M02_SOURCE_CONFLICT", "", "已有区域初始化映射与固定包不一致")
		}
		seen[m.ID] = true
	}
	// Keep batch boundaries fixed for the remaining suffix, even when
	// resuming a package partly loaded by the former single-row writer.
	pending := slices.DeleteFunc(order, func(id string) bool { return seen[id] })
	for len(pending) > 0 {
		n := (len(pending)-1)%catalogBatchSize + 1
		if err := s.createCatalogBatch(ctx, c, pending[:n], byID); err != nil {
			return err
		}
		pending = pending[n:]
	}
	return s.Store.WithinGeoAreaWrite(ctx, c, func(u Unit) error {
		if e := requireCatalog(ctx, u); e != nil {
			return e
		}
		if e := u.PublishCatalog(ctx, p, expected); e != nil {
			return e
		}
		u.Confirm()
		return nil
	})
}

const catalogBatchSize = 10

func (s Service) createCatalogBatch(ctx context.Context, c access.Credentials, ids []string, commands map[string]org.GeoAreaCommand) error {
	_, err := s.runMaintenance(ctx, c, func(u Unit, stop *submission.Reply[org.GeoAreaResult]) error {
		for _, id := range ids {
			cmd := commands[id]
			for {
				work, e := prepareMaintenance(ctx, cmd)
				if e != nil {
					return e
				}
				var row submission.Reply[org.GeoAreaResult]
				if e = work(u, &row); e != nil {
					return e
				}
				// A stored business rejection commits with its predecessors. A
				// denial or failed replay without a terminal aborts the whole batch.
				if row.Result.Outcome == "rejected" {
					stop.Rejection = row.Rejection
					if stop.Rejection == nil {
						code := "M02_SOURCE_CONFLICT"
						if row.Result.ErrorCode != nil {
							code = *row.Result.ErrorCode
						}
						stop.Rejection = fault(code, "", "区域目录原提交已被拒绝，请核对来源")
					}
					return nil
				}
				if row.Rejection != nil {
					return row.Rejection
				}
				if row.Result.Outcome != "not_applied" {
					break
				}
				// A closed submission is immutable. Every restart and concurrent
				// initializer derives the same next submission identity.
				cmd.SubmissionID = stableSubmissionID("geoarea.resume:" + cmd.SubmissionID)
			}
		}
		return nil
	})
	return err
}

func ImportCommand(instance string, m Mapping, name string) org.GeoAreaCommand {
	in := org.GeoAreaImport{ID: m.ID, EffectiveDate: m.Date, Name: name, Origin: org.GeoAreaOrigin{GeoAreaStructure: org.GeoAreaStructure(m.Origin.Structure), Key: m.Origin.Key, SourceVersion: m.Origin.SourceVersion, PackageVersion: m.Origin.PackageVersion, PackageDigest: m.Origin.PackageDigest, ArchiveDigest: m.Origin.ArchiveDigest}}
	b, _ := json.Marshal(in)
	hash := sha256.Sum256(b)
	return org.GeoAreaCommand{Action: "CREATE", Import: in, SubmissionID: stableSubmissionID("geoarea.initialize:" + instance + ":" + m.ID + ":" + m.Origin.PackageDigest), Digest: slices.Clone(hash[:])}
}

// UUIDv5 DNS namespace; deterministic submission identity has no external effect.
func stableSubmissionID(name string) string {
	namespace := []byte{0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	hash := sha1.New()
	_, _ = hash.Write(namespace)
	_, _ = hash.Write([]byte(name))
	b := hash.Sum(nil)[:16]
	b[6] = (b[6] & 0x0f) | 0x50
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
