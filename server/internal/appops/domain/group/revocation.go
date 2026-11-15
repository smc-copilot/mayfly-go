package group

import "strings"

type Relation struct {
	ManagedBy         string
	SourceRef         string
	RemoteRelationRef string
}
type SourceSnapshot struct {
	Complete            bool
	Revision            string
	RemainingSourceRefs []string
}
type Assessment struct {
	Revoke           bool
	Reason           string
	SnapshotRevision string
}

// AssessRevocation produces a proposal only. The trusted resolver must include
// direct, group and public sources for the exact target and the worker must
// revalidate the snapshot immediately before any authorized remote operation.
func AssessRevocation(relation Relation, snapshot SourceSnapshot) Assessment {
	result := Assessment{SnapshotRevision: snapshot.Revision}
	switch {
	case relation.ManagedBy != "mayfly":
		result.Reason = "external_relation"
	case strings.TrimSpace(relation.SourceRef) == "" || strings.TrimSpace(relation.RemoteRelationRef) == "":
		result.Reason = "missing_ownership_evidence"
	case !snapshot.Complete || strings.TrimSpace(snapshot.Revision) == "":
		result.Reason = "incomplete_sources"
	case len(snapshot.RemainingSourceRefs) > 0:
		result.Reason = "remaining_authorization"
	default:
		result.Revoke = true
		result.Reason = "no_remaining_authorization"
	}
	return result
}
