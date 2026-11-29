-- name: InsertUsageSample :exec
INSERT INTO usage_samples (at, template, workspace_id, unit, kind, bytes) VALUES (?, ?, ?, ?, ?, ?);

-- name: HasUsageSampleSince :one
SELECT EXISTS(SELECT 1 FROM usage_samples WHERE workspace_id = ? AND kind = ? AND at > ?);

-- name: DeleteUsageSamplesBefore :exec
DELETE FROM usage_samples WHERE at < ?;

-- name: ListUsageAverages :many
SELECT template, kind, unit, CAST(AVG(bytes) AS INTEGER) AS average, CAST(MAX(bytes) AS INTEGER) AS peak,
  COUNT(*) AS samples
FROM usage_samples GROUP BY template, kind, unit;
