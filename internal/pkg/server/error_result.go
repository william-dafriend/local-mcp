package server

func ErrorResult(err error) CallResult {
	return CallResult{
		Content: []Content{
			{
				Type: "text",
				Text: err.Error(),
			},
		},
		IsError: true,
	}
}
