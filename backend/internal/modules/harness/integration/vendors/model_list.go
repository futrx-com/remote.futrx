package vendors

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// ModelList reads from a vendor, with client, the models its endpoint
// offers key: the newest releasesPerFamily releases of each model family
// it was made for, the newest of every family first, in the order the
// families were given. It returns auth.ErrAPIKeyRejected when the vendor
// rejects key and ErrUnavailable when it gives no usable answer. A nil
// client uses one that times out and does not follow redirects.
type ModelList func(ctx context.Context, client *http.Client, key string) ([]Model, error)

// anthropicModelPage is one page of Anthropic's model list.
type anthropicModelPage struct {
	Data []struct {
		ID             string `json:"id"`
		DisplayName    string `json:"display_name"`
		MaxInputTokens int    `json:"max_input_tokens"`
		Capabilities   *struct {
			ImageInput struct {
				Supported bool `json:"supported"`
			} `json:"image_input"`
		} `json:"capabilities"`
	} `json:"data"`
	HasMore bool   `json:"has_more"`
	LastID  string `json:"last_id"`
}

// openRouterModelList is OpenRouter's model list.
type openRouterModelList struct {
	Data []struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ContextLength int    `json:"context_length"`
		Architecture  struct {
			InputModalities []string `json:"input_modalities"`
		} `json:"architecture"`
	} `json:"data"`
}

// release is a listed Claude model with the family and version its ID
// names, such as opus 5.6.
type release struct {
	model        Model
	family       string
	major, minor int
}

// anthropicModelID matches the ID of a Claude model in Anthropic's list,
// such as claude-opus-5-6, claude-opus-5, or claude-haiku-4-5-20251001:
// its family, major version, and minor version.
var anthropicModelID = regexp.MustCompile(`^claude-([a-z]+)-(\d+)(?:-(\d{1,2}))?(?:-\d{8})?$`)

// openRouterModelID matches the ID of a Claude model in OpenRouter's list,
// such as anthropic/claude-opus-5.6, and no variant of one, such as
// anthropic/claude-opus-5.6:batch: its family, major version, and minor
// version.
var openRouterModelID = regexp.MustCompile(`^anthropic/claude-([a-z]+)-(\d+)(?:\.(\d+))?$`)

// AnthropicModelList returns the ModelList of Anthropic's model list at
// listURL, read page by page with the key as a bearer token, keeping the
// Claude models of families: their display names, context windows, and
// whether they take images.
func AnthropicModelList(listURL string, families ...string) ModelList {
	return func(ctx context.Context, client *http.Client, key string) ([]Model, error) {
		var releases []release
		after := ""
		for range maxModelListPages {
			query := url.Values{"limit": {strconv.Itoa(modelListPageSize)}}
			if after != "" {
				query.Set("after_id", after)
			}
			var page anthropicModelPage
			header := http.Header{anthropicVersionHeader: {anthropicVersion}, "Authorization": {"Bearer " + key}}
			if err := readModelList(ctx, client, listURL+"?"+query.Encode(), header, &page); err != nil {
				return nil, err
			}
			for _, listed := range page.Data {
				// Every Claude model since Claude 3 takes images, so one
				// listed without capabilities is assumed to.
				images := listed.Capabilities == nil || listed.Capabilities.ImageInput.Supported
				model := Model{ID: listed.ID, Label: listed.DisplayName, ContextWindow: listed.MaxInputTokens, Images: images}
				if found, ok := parseRelease(anthropicModelID, model); ok {
					releases = append(releases, found)
				}
			}
			if !page.HasMore || page.LastID == "" {
				return newestReleases(releases, families)
			}
			after = page.LastID
		}
		return nil, fmt.Errorf("%w: the model list has more than %d pages", ErrUnavailable, maxModelListPages)
	}
}

// OpenRouterModelList returns the ModelList of OpenRouter's public model
// list at listURL, read without the key, keeping Anthropic's Claude models
// of families: their names without OpenRouter's "Anthropic: " prefix,
// context windows, and whether they take images.
func OpenRouterModelList(listURL string, families ...string) ModelList {
	return func(ctx context.Context, client *http.Client, _ string) ([]Model, error) {
		var list openRouterModelList
		if err := readModelList(ctx, client, listURL, http.Header{}, &list); err != nil {
			return nil, err
		}
		var releases []release
		for _, listed := range list.Data {
			model := Model{
				ID: listed.ID, Label: strings.TrimPrefix(listed.Name, openRouterLabelPrefix), ContextWindow: listed.ContextLength,
				Images: slices.Contains(listed.Architecture.InputModalities, imageModality),
			}
			if found, ok := parseRelease(openRouterModelID, model); ok {
				releases = append(releases, found)
			}
		}
		return newestReleases(releases, families)
	}
}

// readModelList gets listURL with client and header and decodes the JSON
// reply, read up to maxModelListBytes, into list: auth.ErrAPIKeyRejected
// for a 401 or 403, and ErrUnavailable for any other failure.
func readModelList(ctx context.Context, client *http.Client, listURL string, header http.Header, list any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	request.Header = header
	request.Header.Set("Accept", "application/json")
	response, err := httpClient(client).Do(request)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return auth.ErrAPIKeyRejected
	case response.StatusCode != http.StatusOK:
		return fmt.Errorf("%w: the vendor answered %s", ErrUnavailable, response.Status)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxModelListBytes)).Decode(list); err != nil {
		return fmt.Errorf("%w: the model list could not be read: %v", ErrUnavailable, err)
	}
	return nil
}

// parseRelease returns model with the family and version its ID names, by
// pattern, or false when the ID names none.
func parseRelease(pattern *regexp.Regexp, model Model) (release, bool) {
	match := pattern.FindStringSubmatch(model.ID)
	if match == nil {
		return release{}, false
	}
	major, _ := strconv.Atoi(match[2])
	minor, _ := strconv.Atoi(match[3])
	if model.Label == "" {
		model.Label = model.ID
	}
	return release{model: model, family: match[1], major: major, minor: minor}, true
}

// newestReleases returns the newest releasesPerFamily versions of each of
// families among releases, the newest of every family first, in the order
// of families, with the shortest ID of a version listed under several:
// ErrUnavailable when there are none.
func newestReleases(releases []release, families []string) ([]Model, error) {
	slices.SortStableFunc(releases, func(a, b release) int {
		return cmp.Or(cmp.Compare(b.major, a.major), cmp.Compare(b.minor, a.minor), cmp.Compare(len(a.model.ID), len(b.model.ID)))
	})
	byFamily := map[string][]release{}
	for _, found := range releases {
		kept := byFamily[found.family]
		if n := len(kept); n == releasesPerFamily || n > 0 && kept[n-1].major == found.major && kept[n-1].minor == found.minor {
			continue
		}
		byFamily[found.family] = append(kept, found)
	}
	var models []Model
	for rank := range releasesPerFamily {
		for _, family := range families {
			if kept := byFamily[family]; rank < len(kept) {
				models = append(models, kept[rank].model)
			}
		}
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("%w: the model list names no model of %s", ErrUnavailable, strings.Join(families, ", "))
	}
	return models, nil
}
