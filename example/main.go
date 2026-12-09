package main

import (
	"encoding/json"
	"fmt"

	"github.com/ariefsn/url-metadata"
)

func main() {
	meta, err := urlmetadata.Parse("github.com/ariefsn", urlmetadata.UrlMetadataParseOptions{
		ProbeImages: true,
	})
	if err != nil {
		fmt.Println("Err", err)
		return
	}

	fmt.Println("Title:", meta.BestTitle())
	fmt.Println("Image:", meta.BestImage())
	if ic := meta.BestIcon(); ic != nil {
		fmt.Println("Icon: ", ic.Href)
	}

	b, _ := json.MarshalIndent(urlmetadata.Check(meta), "", "  ")
	fmt.Println(string(b))
}
