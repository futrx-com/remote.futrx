package git

import "context"

// Origin talks to the origin remote of one checkout, with whatever
// credentials the clone stored in its URL.
type Origin struct {
	// git runs commands in the checkout.
	git command
}

// origin is the remote every installation clones from.
const origin = "origin"

// FetchTags fetches every tag and branch the refspec selects, pruning tags and
// branches deleted on origin, so a withdrawn release disappears locally too.
func (o Origin) FetchTags(ctx context.Context) error {
	_, err := o.git.output(ctx, "fetch", "--quiet", "--tags", "--prune", "--prune-tags", origin)
	return err
}

// FetchRef shallowly fetches the single ref or commit ref, without its
// history, so a candidate commit on any branch becomes available to Resolve
// and ResetHard.
func (o Origin) FetchRef(ctx context.Context, ref string) error {
	_, err := o.git.output(ctx, "fetch", "--quiet", "--depth=1", origin, ref)
	return err
}
