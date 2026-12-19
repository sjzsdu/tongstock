package desktop

// SyncService drives the long sync task. The real implementation is
// *SyncController; tests provide an in-memory one.
type SyncService interface {
	Start(codes []string) (<-chan SyncProgress, error)
	Cancel()
}

// BulkSyncService is the optional half of the sync card: the one-click
// bootstrap of a database that has no securities master yet. Views ask for it
// with a type assertion so a fake sync service keeps working.
type BulkSyncService interface {
	StartAll() (<-chan SyncProgress, error)
}
