package postgres

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	r "chnhcm.local/chnhcm/internal/contexts/recruiting/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateQuery(ctx context.Context, c f.Credentials, in r.OfferSearch) (string, error) {
	if in.Person != "" && !f.ValidID(in.Person) {
		return "", f.Fail(400, "OFFER_INPUT", "人员无效")
	}
	var ref string
	err := s.within(ctx, c, true, func(ctx context.Context, u *unit) error {
		if err := u.require(ctx, "read", r.Terms{Person: in.Person}, true); err != nil {
			return err
		}
		keyword := f.NFC(strings.TrimSpace(in.Keyword))
		if keyword == "" || utf8.RuneCountInString(keyword) > 200 {
			return f.Fail(400, "OFFER_QUERY_INPUT", "请输入 1 至 200 个字符的查询条件")
		}
		ref = f.NewID()
		_, err := u.tx.Exec(ctx, `INSERT INTO recruiting.offer_query(instance_id,subject,session_id,ref,person_id,keyword,expires_at)
            VALUES ($1,$2,$3,$4,nullif($5,'')::uuid,$6,clock_timestamp()+interval '30 minutes')`, s.Instance, u.actor, u.session, ref, in.Person, keyword)
		return err
	})
	return ref, err
}

func (u *unit) queryKeyword(ctx context.Context, ref, person string) (string, error) {
	var keyword string
	err := u.tx.QueryRow(ctx, `SELECT keyword FROM recruiting.offer_query
        WHERE instance_id=$1 AND subject=$2 AND session_id=$3 AND ref=$4 AND person_id IS NOT DISTINCT FROM nullif($5,'')::uuid AND expires_at>clock_timestamp()`,
		u.Instance, u.actor, u.session, ref, person).Scan(&keyword)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", f.Fail(404, "OFFER_QUERY_UNAVAILABLE", "录用查询条件已失效，请重新查询")
	}
	return keyword, err
}

func (s *Store) DropSession(ctx context.Context, session string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM recruiting.offer_query WHERE instance_id=$1 AND session_id=$2`, s.Instance, session)
	return err
}

func (s *Store) Sweep(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM recruiting.offer_query WHERE instance_id=$1 AND expires_at<=clock_timestamp()`, s.Instance)
	return err
}
