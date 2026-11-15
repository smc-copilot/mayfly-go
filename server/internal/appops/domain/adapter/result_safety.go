package adapter

// Until an action-specific result contract is verified, no remote-provided
// identifier, free text, or error code is trusted for storage or response.
func SafeResult(r OperationResult) OperationResult {
	unsafe := r.RemoteObjectRef != "" || r.RemoteOperationID != "" || r.RemoteRevision != "" || r.ErrorCode != "" || r.EvidenceRef != "" || r.RedactedSummary != "" || (r.ErrorCategory != "" && r.ErrorCategory != "remote_outcome_unknown" && r.ErrorCategory != "invalid_remote_result" && r.ErrorCategory != "undeclared_remote_metadata")
	if unsafe {
		return OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown", ErrorCategory: "undeclared_remote_metadata"}
	}
	return r
}
