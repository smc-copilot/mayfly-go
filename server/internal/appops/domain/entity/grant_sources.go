package entity

type EffectiveGrantEvidence struct {
	Beneficiary        SubjectRef
	Grant              AccessGrant
	ResolutionEvidence string
}
type GrantSourceSnapshot struct {
	Complete bool
	Revision string
	Grants   []EffectiveGrantEvidence
}
