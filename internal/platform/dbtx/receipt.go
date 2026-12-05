package dbtx

import (
	"bytes"
	f "chnhcm.local/chnhcm/internal/foundation"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
)

// CommandReceipt preserves an operator's exact request and response inside
// the participating domain transaction. The owning adapter supplies its table.
func CommandReceipt[T any](ctx context.Context, table pgx.Identifier, instance, subject, key, resource string, input any, write func() (T, error)) (out T, err error) {
	names := table.Sanitize()
	return CommandReceiptSQL(ctx, table,
		"SELECT digest,fact FROM "+names+" WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3",
		"INSERT INTO "+names+"(instance_id,subject_id,request_id,digest,fact) VALUES($1,$2,$3,$4,$5)",
		instance, subject, key, resource, input, write)
}

// CommandReceiptSQL keeps the lock, digest and retry decision shared while the
// owning domain supplies the projection and insert for its typed receipt.
func CommandReceiptSQL[T any](ctx context.Context, table pgx.Identifier, readSQL, insertSQL, instance, subject, key, resource string, input any, write func() (T, error)) (out T, err error) {
	if !f.ValidID(key) {
		return out, f.Fail(422, "COMMAND_ID", "请使用有效的办理申请号")
	}
	tx, e := Require(ctx)
	if e != nil {
		return out, e
	}
	if e = Lock(ctx, table.Sanitize()+"/"+instance+"/"+subject+"/"+key); e != nil {
		return out, e
	}
	raw, e := json.Marshal(input)
	if e != nil {
		return out, e
	}
	digest := sha256.Sum256(append([]byte(resource+"/"), raw...))
	var prior []byte
	e = tx.QueryRow(ctx, readSQL, instance, subject, key).Scan(&prior, &out)
	if e == nil {
		if !bytes.Equal(digest[:], prior) {
			return out, f.Fail(409, "COMMAND_REUSE", "此申请号已用于其他办理内容")
		}
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	out, e = write()
	if e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, insertSQL, instance, subject, key, digest[:], out)
	return out, e
}
