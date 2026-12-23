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
	read := "SELECT digest,fact FROM " + table.Sanitize() + " WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3"
	save := "INSERT INTO " + table.Sanitize() + "(instance_id,subject_id,request_id,digest,fact) VALUES($1,$2,$3,$4,$5)"
	return RecordedCommand(ctx, table, instance, subject, key, resource, input, read, save, write)
}

// RecordedCommand shares the request lock and digest convention while the owner
// selects and stores its original response using its own typed relations.
func RecordedCommand[T any](ctx context.Context, table pgx.Identifier, instance, subject, key, resource string,
	input any, read, save string, write func() (T, error)) (out T, err error) {
	return RecordedAuthorizedCommand(ctx, table, instance, subject, key, resource, input, read, save, nil, write)
}

// RecordedAuthorizedCommand checks the actual stored action before revealing
// whether a submitted body matches. The comparison and the reauthorization
// use one request lock, one read of the original and the caller's transaction.
func RecordedAuthorizedCommand[T any](ctx context.Context, table pgx.Identifier, instance, subject, key, resource string,
	input any, read, save string, authorize func(T) error, write func() (T, error)) (out T, err error) {
	if !f.ValidID(key) {
		return out, f.Fail(422, "COMMAND_ID", "请使用有效的办理申请号")
	}
	tx, e := Require(ctx)
	if e != nil {
		return out, e
	}
	if e = LockCommand(ctx, table, instance, subject, key); e != nil {
		return out, e
	}
	digest, e := CommandDigest(resource, input)
	if e != nil {
		return out, e
	}

	var prior []byte
	e = tx.QueryRow(ctx, read, instance, subject, key).Scan(&prior, &out)
	if e == nil {
		if authorize != nil {
			if err = authorize(out); err != nil {
				var zero T
				return zero, err
			}
		}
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
	_, e = tx.Exec(ctx, save, instance, subject, key, digest[:], out)
	return out, e
}

// LockCommand serializes an original lookup with RecordedCommand in the same transaction.
func LockCommand(ctx context.Context, table pgx.Identifier, instance, subject, key string) error {
	return Lock(ctx, commandLockKey(table, instance, subject, key))
}
func commandLockKey(table pgx.Identifier, instance, subject, key string) string {
	return table.Sanitize() + "/" + instance + "/" + subject + "/" + key
}

// CommandDigest uses the unmodified resource and wire representation of the original input.
func CommandDigest(resource string, input any) ([sha256.Size]byte, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(append([]byte(resource+"/"), raw...)), nil
}
