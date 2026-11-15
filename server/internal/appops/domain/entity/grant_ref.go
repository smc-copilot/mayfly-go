package entity

// SubjectRef and TargetRef are resolved from trusted server-side records.
type SubjectRef struct {
	Type string
	ID   string
}
type TargetRef struct {
	Type          string
	ID            string
	ResourceScope string
}
type ActionCode string
