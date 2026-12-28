package recommendation

type GenerateRequest struct {
	Type string `json:"type" binding:"required,oneof=weekly workout meal"`
}

type FeedbackRequest struct {
	Rating      string `json:"rating" binding:"required,oneof=useful not_useful"`
	Suitability string `json:"suitability" binding:"omitempty,oneof=general too_difficult too_easy not_suitable"`
	Comment     string `json:"comment" binding:"max=500"`
}
