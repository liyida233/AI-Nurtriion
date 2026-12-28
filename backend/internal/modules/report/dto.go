package report

type GenerateRequest struct {
	PeriodType string `json:"periodType" binding:"required,oneof=daily weekly monthly custom"`
	StartDate  string `json:"startDate"`
	EndDate    string `json:"endDate"`
	IncludeAI  bool   `json:"includeAi"`
}
