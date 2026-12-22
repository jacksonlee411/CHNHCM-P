package public

type Browse struct {
	Purpose, BusinessAt, Account, Person, Assignment, Search string
	Page                                                     int
	History                                                  bool
}
type Choice struct {
	ID            string                `json:"id"`
	Kind          string                `json:"kind"`
	Label         string                `json:"label,omitempty"`
	Code          string                `json:"code,omitempty"`
	Revision      string                `json:"revision,omitempty"`
	SourceVersion string                `json:"sourceVersion,omitempty"`
	Person        string                `json:"personId,omitempty"`
	Assignment    string                `json:"assignmentId,omitempty"`
	Account       string                `json:"accountId,omitempty"`
	Authority     string                `json:"authorityId,omitempty"`
	Capabilities  map[string]Capability `json:"capabilities,omitempty"`
}
type Page[T any] struct {
	Items   []T  `json:"items"`
	Page    int  `json:"page"`
	HasMore bool `json:"hasMore"`
}
type OriginalRef struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision string `json:"revision"`
}
type Receipt struct {
	Assignment string      `json:"assignmentId,omitempty"`
	Month      string      `json:"month,omitempty"`
	RequestID  string      `json:"requestId"`
	Action     string      `json:"action"`
	Original   OriginalRef `json:"original"`
}

type CommitmentView struct {
	Commitment
	Capabilities map[string]Capability `json:"capabilities"`
	Preview      RecognitionPreview    `json:"recognitionPreview"`
}
type RecognitionPreview struct {
	Status     string            `json:"status"`
	Member     string            `json:"memberId"`
	Gross      int64             `json:"grossCents"`
	Personal   int64             `json:"personalCents"`
	Tax        int64             `json:"taxCents"`
	Net        int64             `json:"netCents"`
	IncomeDate string            `json:"incomeDate,omitempty"`
	Event      string            `json:"paymentEventId,omitempty"`
	Request    string            `json:"requestId,omitempty"`
	Lines      []RecognitionLine `json:"lines"`
}
type RecognitionLine struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	Amount      int64  `json:"amountCents"`
	PaymentLine string `json:"paymentLineId,omitempty"`
}
