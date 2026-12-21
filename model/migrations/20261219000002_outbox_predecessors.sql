CREATE INDEX outbox_unpublished_by_aggregate_idx
    ON outbox (aggregate_type, aggregate_id, position)
    WHERE status <> 'published';
