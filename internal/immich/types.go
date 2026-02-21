package immich

type Album struct {
	ID        string  `json:"id"`
	AlbumName string  `json:"albumName"`
	Assets    []Asset `json:"assets"`
}

type Asset struct {
	ID string `json:"id"`
}

type BulkIDs struct {
	IDs []string `json:"ids"`
}

type BulkIDResponse struct {
	ID      string `json:"id"`
	Success bool   `json:"success"`
}

type MetadataSearchRequest struct {
	TakenAfter  string `json:"takenAfter,omitempty"`
	TakenBefore string `json:"takenBefore,omitempty"`
	Type        string `json:"type,omitempty"`
	Page        int    `json:"page,omitempty"`
	Size        int    `json:"size,omitempty"`
}

type SearchResponse struct {
	Assets SearchAssetResponse `json:"assets"`
}

type SearchAssetResponse struct {
	Items    []Asset `json:"items"`
	NextPage *string `json:"nextPage"`
	Total    int     `json:"total"`
	Count    int     `json:"count"`
}
