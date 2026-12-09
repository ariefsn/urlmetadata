package urlmetadata

import (
	"context"
	"sync"
)

// Result is one entry of ParseMany.
type Result struct {
	URL   string       `json:"url"`
	Meta  *UrlMetadata `json:"meta,omitempty"`
	Err   error        `json:"-"`
	Error string       `json:"error,omitempty"`
}

// ParseMany parses urls with at most concurrency requests in flight (default 4). Results keep the
// input order. When ctx is cancelled, the remaining URLs get ctx.Err().
func ParseMany(ctx context.Context, urls []string, concurrency int, opts ...UrlMetadataParseOptions) []Result {
	if concurrency <= 0 {
		concurrency = 4
	}
	out := make([]Result, len(urls))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(concurrency, len(urls)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				r := Result{URL: urls[i]}
				if err := ctx.Err(); err != nil {
					r.Err = err
				} else {
					r.Meta, r.Err = ParseContext(ctx, urls[i], opts...)
				}
				if r.Err != nil {
					r.Error = r.Err.Error()
				}
				out[i] = r
			}
		}()
	}
	for i := range urls {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out
}
